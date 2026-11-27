package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/domain"
)

// URLTTL is how long upload and download URLs work (NFR-07).
const URLTTL = 15 * time.Minute

var errNoStorage = errors.New("task: object storage is not configured")

// UploadInput asks for permission to upload one file.
type UploadInput struct {
	FileName string
	Size     int64
	MimeType string
}

// Upload is the new attachment and the request the client must make to put
// the bytes into object storage.
type Upload struct {
	AttachmentID string
	Request      app.PresignedRequest
}

// RequestUpload records an attachment and presigns the upload of its bytes.
// The file belongs to the caller until a task uses it.
func (s *Service) RequestUpload(ctx context.Context, p app.Principal, in UploadInput) (Upload, error) {
	name, err := domain.NormalizeFileName(in.FileName)
	if err != nil {
		return Upload{}, err
	}
	mimeType, err := domain.NormalizeMimeType(in.MimeType)
	if err != nil {
		return Upload{}, err
	}
	if err := domain.ValidateUploadSize(in.Size); err != nil {
		return Upload{}, err
	}
	if s.d.Storage == nil {
		return Upload{}, errNoStorage
	}
	a := domain.Attachment{
		ID: newID(), WorkspaceID: p.WorkspaceID, UploaderID: p.UserID,
		FileName: name, Size: in.Size, MimeType: mimeType, CreatedAt: s.clock(),
	}
	a.ObjectKey = domain.ObjectKey(a.WorkspaceID, a.ID)
	req, err := s.d.Storage.PresignPut(ctx, a.ObjectKey, a.MimeType, a.Size, URLTTL)
	if err != nil {
		return Upload{}, fmt.Errorf("presign upload: %w", err)
	}
	if _, err := s.d.Repo.InsertAttachment(ctx, a); err != nil {
		return Upload{}, err
	}
	return Upload{AttachmentID: a.ID, Request: req}, nil
}

// AttachmentURL returns a download URL for a file the caller may see: one on a
// task they can read, or their own file that is not attached yet. Everything
// else is not found, in any workspace (NFR-06).
func (s *Service) AttachmentURL(ctx context.Context, p app.Principal, attachmentID string) (app.PresignedRequest, error) {
	a, err := s.d.Repo.Attachment(ctx, p.WorkspaceID, attachmentID)
	if err != nil {
		return app.PresignedRequest{}, err
	}
	if a.TaskID == "" {
		if a.UploaderID != p.UserID {
			return app.PresignedRequest{}, fmt.Errorf("attachment: %w", app.ErrNotFound)
		}
	} else {
		t, err := s.d.Repo.Get(ctx, p.WorkspaceID, a.TaskID)
		if err != nil {
			return app.PresignedRequest{}, err
		}
		if _, err := s.readable(ctx, p, t, nil); err != nil {
			return app.PresignedRequest{}, err
		}
	}
	if s.d.Storage == nil {
		return app.PresignedRequest{}, errNoStorage
	}
	req, err := s.d.Storage.PresignGet(ctx, a.ObjectKey, a.FileName, URLTTL)
	if err != nil {
		return app.PresignedRequest{}, fmt.Errorf("presign download: %w", err)
	}
	return req, nil
}

// AttachmentsOf returns a task's files in upload order.
func (s *Service) AttachmentsOf(ctx context.Context, taskID string) ([]domain.Attachment, error) {
	return s.d.Repo.AttachmentsOf(ctx, taskID)
}

// checkAttachments validates a new set of attachment IDs for a task the caller
// may edit: at most 10, no duplicates, and each one is either already on this
// task or the caller's own unused file.
func (s *Service) checkAttachments(ctx context.Context, p app.Principal, task domain.Task, ids []string) ([]string, error) {
	if len(ids) > domain.MaxAttachments {
		return nil, invalid("at most %d attachments", domain.MaxAttachments)
	}
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		if !validID(raw) {
			return nil, fmt.Errorf("attachment %q: %w", raw, app.ErrNotFound)
		}
		if seen[raw] {
			return nil, invalid("attachment_id %q is listed twice", raw)
		}
		seen[raw] = true
		out = append(out, raw)
	}
	if len(out) == 0 {
		return out, nil
	}
	files, err := s.d.Repo.AttachmentsByIDs(ctx, p.WorkspaceID, out)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]domain.Attachment, len(files))
	for _, f := range files {
		byID[f.ID] = f
	}
	for _, id := range out {
		f, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("attachment %q: %w", id, app.ErrNotFound)
		}
		if f.TaskID != "" && f.TaskID != task.ID {
			return nil, fmt.Errorf("attachment %q: %w", id, app.ErrNotFound)
		}
		if f.TaskID == "" && f.UploaderID != p.UserID {
			return nil, fmt.Errorf("attachment %q: %w", id, app.ErrNotFound)
		}
		if f.TaskID == "" && s.d.Storage != nil {
			if _, err := s.d.Storage.Stat(ctx, f.ObjectKey); err != nil {
				return nil, fmt.Errorf("attachment %q has no bytes: %w", id, app.ErrInvalid)
			}
		}
	}
	return out, nil
}

// replaceAttachments makes ids the task's exact set, inside the caller's
// transaction.
func (s *Service) replaceAttachments(ctx context.Context, p app.Principal, t domain.Task, ids []string) error {
	valid, err := s.checkAttachments(ctx, p, t, ids)
	if err != nil {
		return err
	}
	return s.d.Repo.ReplaceTaskAttachments(ctx, p.WorkspaceID, t.ID, valid)
}
