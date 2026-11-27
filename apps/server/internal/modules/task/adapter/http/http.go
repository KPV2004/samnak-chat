// Package httpadapter maps the task use cases to Huma operations.
package httpadapter

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/adapter/wire"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/domain"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/usecase"
	"github.com/KPV2004/samnak-chat/apps/server/internal/platform/httpx"
)

const tag = "task"

// Handler serves the task endpoints.
type Handler struct {
	uc  *usecase.Service
	log *slog.Logger
}

func New(uc *usecase.Service, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}
	return &Handler{uc: uc, log: log}
}

// Register adds the endpoints to api, a group prefixed with "/task". Every
// operation requires a workspace member; the use cases scope the answer to the
// X-Workspace-ID workspace and to the channels the caller can read.
func (h *Handler) Register(api huma.API, services *app.Services) {
	member := huma.Middlewares{httpx.RequireMember(api, services)}
	op := func(id, method, path, summary string, status int) huma.Operation {
		return huma.Operation{
			OperationID: id, Method: method, Path: path, Summary: summary, DefaultStatus: status,
			Tags: []string{tag}, Security: httpx.BearerAuth, Middlewares: member,
		}
	}
	huma.Register(api, op("task-create-item", http.MethodPost, "/items", "Create a task in a channel", http.StatusCreated), h.create)
	huma.Register(api, op("task-list-items", http.MethodGet, "/items", "List the tasks of channels the caller can read", 0), h.list)
	huma.Register(api, op("task-get-item", http.MethodGet, "/items/{id}", "Get one task", 0), h.get)
	huma.Register(api, op("task-update-item", http.MethodPatch, "/items/{id}", "Edit a task: creator, assignee, owner or admin", 0), h.update)
	huma.Register(api, op("task-move-card", http.MethodPost, "/items/{id}/move", "Move a card between board columns or reorder it", 0), h.moveCard)
	huma.Register(api, op("task-request-upload", http.MethodPost, "/uploads", "Presign the upload of a file of at most 50 MB", http.StatusCreated), h.requestUpload)
	huma.Register(api, op("task-get-attachment", http.MethodGet, "/attachments/{id}", "Get a download URL for a task file", 0), h.attachmentURL)
}

func principal(ctx context.Context) (app.Principal, error) {
	p, ok := app.PrincipalFrom(ctx)
	if !ok {
		return app.Principal{}, app.ErrUnauthorized
	}
	return p, nil
}

// fail maps contract errors to their status. A client that hung up is not a
// server fault and is not logged. Anything else is logged and answered as a
// plain 500 so internals never reach the client.
func (h *Handler) fail(ctx context.Context, err error) error {
	var status int
	switch {
	case errors.Is(err, app.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, app.ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, app.ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, app.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, app.ErrConflict):
		status = http.StatusConflict
	case httpx.ClientAborted(ctx, err):
		return huma.NewError(httpx.StatusClientClosedRequest, "client closed request")
	default:
		h.log.ErrorContext(ctx, "task: request failed", "request_id", httpx.RequestID(ctx), "error", err)
		return huma.NewError(http.StatusInternalServerError, "internal error")
	}
	return huma.NewError(status, err.Error())
}

// CreateTaskRequest is the body of POST /task/items.
type CreateTaskRequest struct {
	ChannelID       string        `json:"channel_id" maxLength:"36" doc:"The channel the task belongs to; the caller must be able to read it"`
	Title           string        `json:"title" minLength:"1" maxLength:"200"`
	Description     string        `json:"description,omitempty" maxLength:"4000"`
	AssigneeID      string        `json:"assignee_id,omitempty" maxLength:"36" doc:"An active member who can read the channel"`
	DueAt           *time.Time    `json:"due_at,omitempty"`
	Priority        string        `json:"priority,omitempty" enum:"low,normal,high" doc:"Defaults to normal"`
	SourceMessageID string        `json:"source_message_id,omitempty" maxLength:"36" doc:"The message the task was created from"`
	ProjectID       string        `json:"project_id,omitempty" maxLength:"36" doc:"The board the card belongs to"`
	ProjectColumnID string        `json:"project_column_id,omitempty" maxLength:"36" doc:"The column the card starts in; must be on project_id"`
	AttachmentIDs   AttachmentIDs `json:"attachment_ids,omitempty" doc:"Uploaded files of the caller to attach; at most 10"`
}

type createInput struct {
	Body CreateTaskRequest
}

type taskOutput struct {
	Body wire.Task
}

func (h *Handler) create(ctx context.Context, in *createInput) (*taskOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	b := in.Body
	t, err := h.uc.Create(ctx, p, usecase.CreateInput{
		ChannelID: b.ChannelID, Title: b.Title, Description: b.Description, AssigneeID: b.AssigneeID, DueAt: b.DueAt,
		Priority: domain.Priority(b.Priority), SourceMessageID: b.SourceMessageID, ProjectID: b.ProjectID, ProjectColumnID: b.ProjectColumnID, AttachmentIDs: []string(b.AttachmentIDs),
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &taskOutput{Body: wire.ToTask(t)}, nil
}

type listInput struct {
	Assignee  string `query:"assignee" enum:"me,any" doc:"me keeps tasks assigned to the caller; any (the default) does not filter"`
	Creator   string `query:"creator" enum:"me" doc:"me keeps tasks the caller created"`
	Status    string `query:"status" maxLength:"15" doc:"Comma-separated statuses: todo, doing, done"`
	ChannelID string `query:"channel_id" maxLength:"36"`
	ProjectID string `query:"project_id" maxLength:"36" doc:"Only cards of this board"`
	ColumnID  string `query:"project_column_id" maxLength:"36" doc:"Only cards in this column"`
	Due       string `query:"due" enum:"overdue,today,week" doc:"overdue: past due and not done. today: due this UTC day. week: due from the start of this UTC day for seven days"`
	Cursor    string `query:"cursor" maxLength:"256" doc:"next_cursor of the previous page; opaque on a board"`
	Limit     int    `query:"limit" default:"50" minimum:"1" maximum:"100" doc:"Page size"`
}

// TaskPage is one page of tasks, newest first.
type TaskPage struct {
	Items      []wire.Task `json:"items" nullable:"false"`
	NextCursor *string     `json:"next_cursor" doc:"Pass it as cursor for the next page; null on the last page"`
}

type listOutput struct {
	Body TaskPage
}

func (h *Handler) list(ctx context.Context, in *listInput) (*listOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	q := usecase.ListQuery{
		Assignee: in.Assignee, Creator: in.Creator, ChannelID: in.ChannelID, ProjectID: in.ProjectID, ColumnID: in.ColumnID, Due: in.Due, Cursor: in.Cursor, Limit: in.Limit,
	}
	for _, s := range strings.Split(in.Status, ",") {
		if s = strings.TrimSpace(s); s != "" {
			q.Statuses = append(q.Statuses, s)
		}
	}
	page, err := h.uc.List(ctx, p, q)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := &listOutput{Body: TaskPage{Items: wire.ToTasks(page.Items)}}
	if page.NextCursor != "" {
		out.Body.NextCursor = &page.NextCursor
	}
	return out, nil
}

type idInput struct {
	ID string `path:"id"`
}

func (h *Handler) get(ctx context.Context, in *idInput) (*taskOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	t, err := h.uc.Get(ctx, p, in.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	body := wire.ToTask(t)
	files, err := h.uc.AttachmentsOf(ctx, t.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	body.Attachments = wire.ToAttachments(files)
	return &taskOutput{Body: body}, nil
}

// nullable is a JSON field that can be absent (leave alone), null (clear) or
// a value (set).
type nullable[T any] struct {
	set, null bool
	value     T
}

func (n *nullable[T]) UnmarshalJSON(b []byte) error {
	n.set = true
	if string(b) == "null" {
		n.null = true
		return nil
	}
	return json.Unmarshal(b, &n.value)
}

// Schema describes the field as the value type or null.
func (nullable[T]) Schema(r huma.Registry) *huma.Schema {
	s := *r.Schema(reflect.TypeFor[T](), false, "")
	s.Nullable = true
	return &s
}

// UpdateTaskRequest is the body of PATCH /task/items/{id}. A field that is
// left out stays as it is; assignee_id and due_at can be null to clear them.
type UpdateTaskRequest struct {
	Title       *string             `json:"title,omitempty" minLength:"1" maxLength:"200"`
	Description *string             `json:"description,omitempty" maxLength:"4000"`
	AssigneeID  nullable[string]    `json:"assignee_id,omitempty" maxLength:"36" doc:"An active member who can read the channel; null clears it"`
	DueAt       nullable[time.Time] `json:"due_at,omitempty" doc:"null clears it; a new date is announced again"`
	Priority    *string             `json:"priority,omitempty" enum:"low,normal,high"`
	Status      *string             `json:"status,omitempty" enum:"todo,doing,done"`
	// Board placement (P-4..P-6). null clears project_id/project_column_id or
	// project_position; leaving a field out keeps it.
	ProjectID       nullable[string] `json:"project_id,omitempty" maxLength:"36" doc:"The board the card belongs to; null removes it from the board"`
	ProjectColumnID nullable[string] `json:"project_column_id,omitempty" maxLength:"36" doc:"The column the card sits in; must be on project_id"`
	ProjectPosition nullable[int]    `json:"project_position,omitempty" minimum:"0" maximum:"100000" doc:"0-based place in the column"`
	AttachmentIDs   *AttachmentIDs   `json:"attachment_ids,omitempty" doc:"Replace the task's files with these; omit to keep them, [] to remove all"`
}

type updateInput struct {
	ID   string `path:"id"`
	Body UpdateTaskRequest
}

func (h *Handler) update(ctx context.Context, in *updateInput) (*taskOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	b := in.Body
	patch := domain.Patch{Title: b.Title, Description: b.Description}
	if b.Priority != nil {
		pr := domain.Priority(*b.Priority)
		patch.Priority = &pr
	}
	if b.Status != nil {
		st := domain.Status(*b.Status)
		patch.Status = &st
	}
	if b.AssigneeID.set {
		patch.AssigneeSet = true
		if !b.AssigneeID.null {
			patch.AssigneeID = b.AssigneeID.value
		}
	}
	if b.DueAt.set {
		patch.DueSet = true
		if !b.DueAt.null {
			due := b.DueAt.value
			patch.DueAt = &due
		}
	}
	if b.ProjectID.set {
		patch.ProjectSet = true
		if !b.ProjectID.null {
			patch.ProjectID = b.ProjectID.value
		}
	}
	if b.ProjectColumnID.set {
		patch.ColumnSet = true
		if !b.ProjectColumnID.null {
			patch.ColumnID = b.ProjectColumnID.value
		}
	}
	if b.ProjectPosition.set {
		patch.PositionSet = true
		if !b.ProjectPosition.null {
			v := b.ProjectPosition.value
			patch.Position = &v
		}
	}
	var files []string
	if b.AttachmentIDs != nil {
		files = make([]string, len(*b.AttachmentIDs))
		for i, id := range *b.AttachmentIDs {
			files[i] = id
		}
	}
	t, err := h.uc.Update(ctx, p, in.ID, patch, files)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &taskOutput{Body: wire.ToTask(t)}, nil
}

type moveInput struct {
	ID   string `path:"id" maxLength:"36"`
	Body struct {
		ColumnID string `json:"column_id" minLength:"1" maxLength:"36"`
		Position int    `json:"position" minimum:"0" maximum:"100000" doc:"0-based place in the column; past the end appends"`
	}
}

func (h *Handler) moveCard(ctx context.Context, in *moveInput) (*taskOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	t, err := h.uc.MoveCard(ctx, p, in.ID, in.Body.ColumnID, in.Body.Position)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &taskOutput{Body: wire.ToTask(t)}, nil
}

// detail returns a task with its files.
func (h *Handler) detail(ctx context.Context, t domain.Task) (*taskOutput, error) {
	body := wire.ToTask(t)
	files, err := h.uc.AttachmentsOf(ctx, t.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	body.Attachments = wire.ToAttachments(files)
	return &taskOutput{Body: body}, nil
}

// TaskUpload is the request the client makes to object storage.
type TaskUpload struct {
	URL       string            `json:"url" doc:"Presigned URL; send the file bytes to it"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers" nullable:"false" doc:"Send exactly these headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

type uploadInput struct {
	Body struct {
		FileName string `json:"file_name" minLength:"1" maxLength:"255"`
		Size     int64  `json:"size" minimum:"1" maximum:"52428800" doc:"Bytes, at most 50 MB"`
		MimeType string `json:"mime_type" minLength:"3" maxLength:"127" example:"application/pdf"`
	}
}

func (h *Handler) requestUpload(ctx context.Context, in *uploadInput) (*struct {
	Body struct {
		AttachmentID string     `json:"attachment_id" doc:"Pass it in attachment_ids when creating or editing the task"`
		Upload       TaskUpload `json:"upload" doc:"Upload with PUT before attaching; expires after 15 minutes"`
	}
}, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	up, err := h.uc.RequestUpload(ctx, p, usecase.UploadInput{FileName: in.Body.FileName, Size: in.Body.Size, MimeType: in.Body.MimeType})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := &struct {
		Body struct {
			AttachmentID string     `json:"attachment_id" doc:"Pass it in attachment_ids when creating or editing the task"`
			Upload       TaskUpload `json:"upload" doc:"Upload with PUT before attaching; expires after 15 minutes"`
		}
	}{}
	out.Body.AttachmentID = up.AttachmentID
	out.Body.Upload = TaskUpload{URL: up.Request.URL, Method: up.Request.Method, Headers: up.Request.Headers, ExpiresAt: up.Request.ExpiresAt.UTC()}
	if out.Body.Upload.Headers == nil {
		out.Body.Upload.Headers = map[string]string{}
	}
	return out, nil
}

func (h *Handler) attachmentURL(ctx context.Context, in *idInput) (*struct {
	Body struct {
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expires_at"`
	}
}, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	req, err := h.uc.AttachmentURL(ctx, p, in.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := &struct {
		Body struct {
			URL       string    `json:"url"`
			ExpiresAt time.Time `json:"expires_at"`
		}
	}{}
	out.Body.URL, out.Body.ExpiresAt = req.URL, req.ExpiresAt.UTC()
	return out, nil
}

// AttachmentIDs is a list of attachment UUIDs. The custom schema bounds each
// item, so the input-limit check sees a limit on the strings themselves.
type AttachmentIDs []string

func (AttachmentIDs) Schema(r huma.Registry) *huma.Schema {
	s := *r.Schema(reflect.TypeFor[[]string](), false, "")
	maxItems := 10
	s.MaxItems = &maxItems
	if s.Items != nil {
		minLen, maxLen := 1, 36
		s.Items.MinLength, s.Items.MaxLength = &minLen, &maxLen
	}
	return &s
}
