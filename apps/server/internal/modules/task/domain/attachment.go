package domain

import (
	"fmt"
	"mime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
)

// MaxUploadBytes is the largest file a task may hold (50 MB).
const (
	MaxUploadBytes = 52428800
	MaxFileRunes   = 255
	MaxMimeBytes   = 127
	MaxAttachments = 10
)

// Attachment is one file uploaded for a task. TaskID is empty while the file
// is not attached to any task.
type Attachment struct {
	ID          string
	TaskID      string
	WorkspaceID string
	UploaderID  string
	ObjectKey   string
	FileName    string
	Size        int64
	MimeType    string
	CreatedAt   time.Time
}

// ObjectKey is where the bytes live: task/{workspace_id}/{attachment_id}.
func ObjectKey(workspaceID, attachmentID string) string {
	return "task/" + workspaceID + "/" + attachmentID
}

// NormalizeFileName reduces name to its base name and checks it.
func NormalizeFileName(name string) (string, error) {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || utf8.RuneCountInString(name) > MaxFileRunes {
		return "", invalid("file_name must be 1 to %d characters", MaxFileRunes)
	}
	if !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return "", invalid("file_name must not contain control characters")
	}
	return name, nil
}

// NormalizeMimeType returns the lower-case type/subtype.
func NormalizeMimeType(mimeType string) (string, error) {
	mt, _, err := mime.ParseMediaType(mimeType)
	if err != nil || len(mt) > MaxMimeBytes || !strings.Contains(mt, "/") || strings.HasSuffix(mt, "/") {
		return "", invalid("mime_type must look like type/subtype")
	}
	return mt, nil
}

// ValidateUploadSize checks size is between 1 byte and 50 MB.
func ValidateUploadSize(size int64) error {
	if size < 1 || size > MaxUploadBytes {
		return invalid("size must be between 1 byte and %d MB", MaxUploadBytes>>20)
	}
	return nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf(format+": %w", append(args, app.ErrInvalid)...)
}
