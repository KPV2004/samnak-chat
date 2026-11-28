// Package httpadapter maps the project use cases to Huma operations.
package httpadapter

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/domain"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/usecase"
	"github.com/KPV2004/samnak-chat/apps/server/internal/platform/httpx"
)

const tag = "project"

// Handler serves the project board endpoints.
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

// Project is the API shape of a board.
type Project struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspace_id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	DueAt       *time.Time `json:"due_at"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ArchivedAt  *time.Time `json:"archived_at"`
	TaskCount   int        `json:"task_count" doc:"Cards the caller can read on this board; always set on a board, 0 in a list unless with_counts is true"`
	TicketCount int        `json:"ticket_count" doc:"Tickets of this board the caller may see; filled like task_count"`
}

// Column is the API shape of one board column.
type Column struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"project_id"`
	Name      string    `json:"name"`
	Position  int       `json:"position"`
	StatusKey *string   `json:"status_key"`
	CreatedAt time.Time `json:"created_at"`
}

func toProject(p domain.Project) Project {
	return Project{
		ID: p.ID, WorkspaceID: p.WorkspaceID, Name: p.Name, Description: p.Description, Status: string(p.Status),
		DueAt: p.DueAt, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, ArchivedAt: p.ArchivedAt,
		TaskCount: p.TaskCount, TicketCount: p.TicketCount,
	}
}

func toColumn(c domain.Column) Column {
	var key *string
	if c.StatusKey != "" {
		v := c.StatusKey
		key = &v
	}
	return Column{ID: c.ID, ProjectID: c.ProjectID, Name: c.Name, Position: c.Position, StatusKey: key, CreatedAt: c.CreatedAt}
}

// Register adds the endpoints to api, a group prefixed with "/project". Every
// operation requires a workspace member; the use cases scope to the
// X-Workspace-ID workspace.
func (h *Handler) Register(api huma.API, services *app.Services) {
	member := huma.Middlewares{httpx.RequireMember(api, services)}
	op := func(id, method, path, summary string, status int) huma.Operation {
		return huma.Operation{
			OperationID: id, Method: method, Path: path, Summary: summary, DefaultStatus: status,
			Tags: []string{tag}, Security: httpx.BearerAuth, Middlewares: member,
		}
	}
	huma.Register(api, op("project-create", http.MethodPost, "/projects", "Create a board with its columns", http.StatusCreated), h.create)
	huma.Register(api, op("project-list", http.MethodGet, "/projects", "List the workspace's boards", 0), h.list)
	huma.Register(api, op("project-get", http.MethodGet, "/projects/{id}", "Get a board with its columns", 0), h.get)
	huma.Register(api, op("project-update", http.MethodPatch, "/projects/{id}", "Edit a board: owner, admin or creator", 0), h.update)
	huma.Register(api, op("project-archive", http.MethodDelete, "/projects/{id}", "Archive a board: owner, admin or creator", http.StatusNoContent), h.archive)
	huma.Register(api, op("project-restore", http.MethodPost, "/projects/{id}/restore", "Restore an archived board: owner, admin or creator", http.StatusNoContent), h.restore)
	huma.Register(api, op("project-create-column", http.MethodPost, "/projects/{id}/columns", "Add a column", http.StatusCreated), h.addColumn)
	huma.Register(api, op("project-update-column", http.MethodPatch, "/projects/{id}/columns/{columnID}", "Rename a column", 0), h.renameColumn)
	huma.Register(api, op("project-reorder-columns", http.MethodPut, "/projects/{id}/columns", "Set the column order", 0), h.reorderColumns)
	huma.Register(api, op("project-delete-column", http.MethodDelete, "/projects/{id}/columns/{columnID}", "Delete a column and move its cards", 0), h.deleteColumn)
}

func principal(ctx context.Context) (app.Principal, error) {
	p, ok := app.PrincipalFrom(ctx)
	if !ok {
		return app.Principal{}, app.ErrUnauthorized
	}
	return p, nil
}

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
		h.log.ErrorContext(ctx, "project: request failed", "request_id", httpx.RequestID(ctx), "error", err)
		return huma.NewError(http.StatusInternalServerError, "internal error")
	}
	return huma.NewError(status, err.Error())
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

// CreateRequest is the body of POST /project/projects.
type CreateRequest struct {
	Name        string     `json:"name" minLength:"1" maxLength:"100"`
	Description string     `json:"description,omitempty" maxLength:"4000"`
	Status      string     `json:"status,omitempty" enum:"active,in_progress,completed" doc:"Defaults to active"`
	DueAt       *time.Time `json:"due_at,omitempty"`
}

// Board is a board with its columns.
type Board struct {
	Project Project  `json:"project"`
	Columns []Column `json:"columns" nullable:"false"`
}

type boardOutput struct {
	Body Board
}

func (h *Handler) create(ctx context.Context, in *struct{ Body CreateRequest }) (*boardOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	b := in.Body
	proj, cols, err := h.uc.Create(ctx, p, usecase.CreateProjectInput{
		Name: b.Name, Description: b.Description, Status: domain.Status(b.Status), DueAt: b.DueAt,
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := Board{Project: toProject(proj), Columns: make([]Column, len(cols))}
	for i, c := range cols {
		out.Columns[i] = toColumn(c)
	}
	return &boardOutput{Body: out}, nil
}

type listInput struct {
	Status     string `query:"status" enum:"active,in_progress,completed" doc:"Filter by status"`
	Archived   string `query:"archived" enum:"active,archived,all" default:"active" doc:"active (the default) hides archived boards; all shows both"`
	WithCounts bool   `query:"with_counts" default:"false" doc:"Count the cards the caller can read on each board"`
}

type listOutput struct {
	Body struct {
		Items []Project `json:"items" nullable:"false"`
	}
}

func (h *Handler) list(ctx context.Context, in *listInput) (*listOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	items, err := h.uc.List(ctx, p, domain.Status(in.Status), in.Archived, in.WithCounts)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := &listOutput{}
	out.Body.Items = make([]Project, len(items))
	for i, item := range items {
		out.Body.Items[i] = toProject(item)
	}
	return out, nil
}

type idInput struct {
	ID string `path:"id" maxLength:"36"`
}

func (h *Handler) get(ctx context.Context, in *idInput) (*boardOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	proj, cols, err := h.uc.Get(ctx, p, in.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := Board{Project: toProject(proj), Columns: make([]Column, len(cols))}
	for i, c := range cols {
		out.Columns[i] = toColumn(c)
	}
	return &boardOutput{Body: out}, nil
}

// UpdateRequest is the body of PATCH /project/projects/{id}.
type UpdateRequest struct {
	Name        *string             `json:"name,omitempty" minLength:"1" maxLength:"100"`
	Description *string             `json:"description,omitempty" maxLength:"4000"`
	Status      *string             `json:"status,omitempty" enum:"active,in_progress,completed"`
	DueAt       nullable[time.Time] `json:"due_at,omitempty" doc:"null clears it"`
}

type projectOutput struct {
	Body Project
}

func (h *Handler) update(ctx context.Context, in *struct {
	ID   string `path:"id" maxLength:"36"`
	Body UpdateRequest
}) (*projectOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	b := in.Body
	var status *domain.Status
	if b.Status != nil {
		v := domain.Status(*b.Status)
		status = &v
	}
	proj, err := h.uc.Patch(ctx, p, in.ID, usecase.PatchProjectInput{
		Name: b.Name, Description: b.Description, Status: status, DueAt: dueAt(b.DueAt), ClearDue: b.DueAt.set && b.DueAt.null,
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &projectOutput{Body: toProject(proj)}, nil
}

func (h *Handler) restore(ctx context.Context, in *idInput) (*struct{}, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if err := h.uc.Restore(ctx, p, in.ID); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &struct{}{}, nil
}

func (h *Handler) archive(ctx context.Context, in *idInput) (*struct{}, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if err := h.uc.Archive(ctx, p, in.ID); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &struct{}{}, nil
}

// addColumnRequest is the body of POST /project/projects/{id}/columns.
type addColumnRequest struct {
	Name      string           `json:"name" minLength:"1" maxLength:"60"`
	StatusKey nullable[string] `json:"status_key,omitempty" enum:"todo,doing,done" doc:"Optional task status this column maps to"`
}

// updateColumnRequest is the body of PATCH .../columns/{columnID}: a field left
// out stays as it is; status_key null clears it.
type updateColumnRequest struct {
	Name      *string          `json:"name,omitempty" minLength:"1" maxLength:"60"`
	StatusKey nullable[string] `json:"status_key,omitempty" enum:"todo,doing,done" doc:"Optional task status this column maps to; null clears it"`
}

// dueAt returns the value of the nullable date when it is set and not null.
func dueAt(n nullable[time.Time]) *time.Time {
	if !n.set || n.null {
		return nil
	}
	v := n.value
	return &v
}

type columnOutput struct {
	Body Column
}

func (h *Handler) addColumn(ctx context.Context, in *struct {
	ID   string `path:"id" maxLength:"36"`
	Body addColumnRequest
}) (*columnOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	c, err := h.uc.AddColumn(ctx, p, in.ID, in.Body.Name, statusKey(in.Body.StatusKey))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &columnOutput{Body: toColumn(c)}, nil
}

func (h *Handler) renameColumn(ctx context.Context, in *struct {
	ID       string `path:"id" maxLength:"36"`
	ColumnID string `path:"columnID" maxLength:"36"`
	Body     updateColumnRequest
}) (*columnOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	name := ""
	if in.Body.Name != nil {
		name = *in.Body.Name
	}
	c, err := h.uc.RenameColumn(ctx, p, in.ID, in.ColumnID, name, statusKeyPtr(in.Body.StatusKey))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &columnOutput{Body: toColumn(c)}, nil
}

func (h *Handler) reorderColumns(ctx context.Context, in *struct {
	ID   string `path:"id" maxLength:"36"`
	Body struct {
		Columns []struct {
			ID string `json:"id" minLength:"1" maxLength:"36"`
		} `json:"columns" minItems:"1" maxItems:"50" doc:"Every column of the board exactly once, in the new order"`
	}
}) (*struct {
	Body struct {
		Items []Column `json:"items" nullable:"false"`
	}
}, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	ids := make([]string, len(in.Body.Columns))
	for i, c := range in.Body.Columns {
		ids[i] = c.ID
	}
	cols, err := h.uc.ReorderColumns(ctx, p, in.ID, ids)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := &struct {
		Body struct {
			Items []Column `json:"items" nullable:"false"`
		}
	}{}
	out.Body.Items = make([]Column, len(cols))
	for i, c := range cols {
		out.Body.Items[i] = toColumn(c)
	}
	return out, nil
}

func (h *Handler) deleteColumn(ctx context.Context, in *struct {
	ID       string `path:"id" maxLength:"36"`
	ColumnID string `path:"columnID" maxLength:"36"`
	Target   string `query:"target_column_id" maxLength:"36" doc:"Where the cards of the deleted column move; defaults to the first remaining column"`
}) (*struct {
	Body struct {
		Items []Column `json:"items" nullable:"false"`
	}
}, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	cols, err := h.uc.DeleteColumn(ctx, p, in.ID, in.ColumnID, in.Target)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := &struct {
		Body struct {
			Items []Column `json:"items" nullable:"false"`
		}
	}{}
	out.Body.Items = make([]Column, len(cols))
	for i, c := range cols {
		out.Body.Items[i] = toColumn(c)
	}
	return out, nil
}

// statusKey returns the value or empty when the field is absent.
func statusKey(n nullable[string]) string {
	if !n.set || n.null {
		return ""
	}
	return n.value
}

// statusKeyPtr distinguishes absent (nil, keep) from null (clear).
func statusKeyPtr(n nullable[string]) *string {
	if !n.set {
		return nil
	}
	if n.null {
		v := ""
		return &v
	}
	v := n.value
	return &v
}
