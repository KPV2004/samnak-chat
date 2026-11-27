// Package postgres implements the project Repository with sqlc queries.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/adapter/postgres/gen"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/domain"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/usecase"
	"github.com/KPV2004/samnak-chat/apps/server/internal/platform/database"
)

// Repo implements usecase.Repository. It runs on the transaction in the
// context when there is one, otherwise on the pool.
type Repo struct {
	pool *pgxpool.Pool
}

var _ usecase.Repository = (*Repo)(nil)

// New returns a Repo. pool may be nil when the process builds the OpenAPI
// document without a database; every call then fails with an error.
func New(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

func (r *Repo) q(ctx context.Context) (*gen.Queries, error) {
	if r.pool == nil {
		return nil, errors.New("project: database is not configured")
	}
	return gen.New(database.Querier(ctx, r.pool)), nil
}

func id(s string) (uuid.UUID, error) {
	u, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%q: %w", s, app.ErrNotFound)
	}
	return u, nil
}

func wrap(err error, what string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", what, app.ErrNotFound)
	}
	return err
}

func projectOf(r gen.ProjectProject) domain.Project {
	return domain.Project{
		ID: r.ID.String(), WorkspaceID: r.WorkspaceID.String(), Name: r.Name, Description: r.Description,
		Status: domain.Status(r.Status), DueAt: r.DueAt, CreatedBy: r.CreatedBy.String(),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ArchivedAt: r.ArchivedAt,
	}
}

func columnOf(r gen.ProjectColumn) domain.Column {
	key := ""
	if r.StatusKey != nil {
		key = *r.StatusKey
	}
	return domain.Column{ID: r.ID.String(), ProjectID: r.ProjectID.String(), Name: r.Name, Position: int(r.Position), StatusKey: key, CreatedAt: r.CreatedAt}
}

func (r *Repo) InsertProject(ctx context.Context, p domain.Project) (domain.Project, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Project{}, err
	}
	pid, err := id(p.ID)
	if err != nil {
		return domain.Project{}, err
	}
	wid, err := id(p.WorkspaceID)
	if err != nil {
		return domain.Project{}, err
	}
	cid, err := id(p.CreatedBy)
	if err != nil {
		return domain.Project{}, err
	}
	row, err := q.InsertProject(ctx, gen.InsertProjectParams{
		ID: pid, WorkspaceID: wid, Name: p.Name, Description: p.Description, Status: string(p.Status),
		DueAt: p.DueAt, CreatedBy: cid, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	})
	return projectOf(row), wrap(err, "project")
}

func (r *Repo) GetProject(ctx context.Context, workspaceID, pid string) (domain.Project, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Project{}, err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return domain.Project{}, err
	}
	uid, err := id(pid)
	if err != nil {
		return domain.Project{}, err
	}
	row, err := q.GetProject(ctx, gen.GetProjectParams{ID: uid, WorkspaceID: wid})
	return projectOf(row), wrap(err, "project")
}

func (r *Repo) ListProjects(ctx context.Context, workspaceID string, status domain.Status, archived string) ([]domain.Project, error) {
	q, err := r.q(ctx)
	if err != nil {
		return nil, err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return nil, err
	}
	var st *string
	if status != "" {
		v := string(status)
		st = &v
	}
	if archived == "" {
		archived = "active"
	}
	rows, err := q.ListProjects(ctx, gen.ListProjectsParams{WorkspaceID: wid, Status: st, Archived: archived})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Project, len(rows))
	for i, row := range rows {
		out[i] = projectOf(row)
	}
	return out, nil
}

func (r *Repo) UpdateProject(ctx context.Context, p domain.Project) (domain.Project, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Project{}, err
	}
	uid, err := id(p.ID)
	if err != nil {
		return domain.Project{}, err
	}
	wid, err := id(p.WorkspaceID)
	if err != nil {
		return domain.Project{}, err
	}
	row, err := q.UpdateProject(ctx, gen.UpdateProjectParams{
		Name: p.Name, Description: p.Description, Status: string(p.Status), DueAt: p.DueAt,
		UpdatedAt: p.UpdatedAt, ID: uid, WorkspaceID: wid,
	})
	return projectOf(row), wrap(err, "project")
}

func (r *Repo) ArchiveProject(ctx context.Context, workspaceID, pid string, now time.Time) error {
	q, err := r.q(ctx)
	if err != nil {
		return err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return err
	}
	uid, err := id(pid)
	if err != nil {
		return err
	}
	return wrap(q.ArchiveProject(ctx, gen.ArchiveProjectParams{ArchivedAt: &now, UpdatedAt: now, ID: uid, WorkspaceID: wid}), "project")
}

// RestoreProject clears archived_at; it is idempotent.
func (r *Repo) RestoreProject(ctx context.Context, workspaceID, pid string, now time.Time) error {
	q, err := r.q(ctx)
	if err != nil {
		return err
	}
	wid, err := id(workspaceID)
	if err != nil {
		return err
	}
	uid, err := id(pid)
	if err != nil {
		return err
	}
	return wrap(q.RestoreProject(ctx, gen.RestoreProjectParams{UpdatedAt: now, ID: uid, WorkspaceID: wid}), "project")
}

func (r *Repo) InsertColumn(ctx context.Context, c domain.Column) (domain.Column, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Column{}, err
	}
	cid, err := id(c.ID)
	if err != nil {
		return domain.Column{}, err
	}
	pid, err := id(c.ProjectID)
	if err != nil {
		return domain.Column{}, err
	}
	var key *string
	if c.StatusKey != "" {
		v := c.StatusKey
		key = &v
	}
	row, err := q.InsertColumn(ctx, gen.InsertColumnParams{ID: cid, ProjectID: pid, Name: c.Name, Position: int32(c.Position), StatusKey: key, CreatedAt: c.CreatedAt})
	return columnOf(row), wrap(err, "column")
}

func (r *Repo) GetColumn(ctx context.Context, projectID, cid string) (domain.Column, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Column{}, err
	}
	pid, err := id(projectID)
	if err != nil {
		return domain.Column{}, err
	}
	c, err := id(cid)
	if err != nil {
		return domain.Column{}, err
	}
	row, err := q.GetColumn(ctx, gen.GetColumnParams{ID: c, ProjectID: pid})
	return columnOf(row), wrap(err, "column")
}

func (r *Repo) ListColumns(ctx context.Context, projectID string) ([]domain.Column, error) {
	q, err := r.q(ctx)
	if err != nil {
		return nil, err
	}
	pid, err := id(projectID)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListColumns(ctx, pid)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Column, len(rows))
	for i, row := range rows {
		out[i] = columnOf(row)
	}
	return out, nil
}

func (r *Repo) UpdateColumn(ctx context.Context, c domain.Column) (domain.Column, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Column{}, err
	}
	cid, err := id(c.ID)
	if err != nil {
		return domain.Column{}, err
	}
	pid, err := id(c.ProjectID)
	if err != nil {
		return domain.Column{}, err
	}
	var key *string
	if c.StatusKey != "" {
		v := c.StatusKey
		key = &v
	}
	row, err := q.UpdateColumn(ctx, gen.UpdateColumnParams{Name: c.Name, StatusKey: key, ID: cid, ProjectID: pid})
	return columnOf(row), wrap(err, "column")
}

func (r *Repo) DeleteColumn(ctx context.Context, projectID, cid string) error {
	q, err := r.q(ctx)
	if err != nil {
		return err
	}
	pid, err := id(projectID)
	if err != nil {
		return err
	}
	c, err := id(cid)
	if err != nil {
		return err
	}
	return wrap(q.DeleteColumn(ctx, gen.DeleteColumnParams{ID: c, ProjectID: pid}), "column")
}

func (r *Repo) ReorderColumns(ctx context.Context, projectID string, ids []string) error {
	q, err := r.q(ctx)
	if err != nil {
		return err
	}
	pid, err := id(projectID)
	if err != nil {
		return err
	}
	// Two phases so the unique (project_id, position) never collides: park
	// every column far above its final position first, then write the order.
	for i, raw := range ids {
		c, err := id(raw)
		if err != nil {
			return err
		}
		if err := q.ReorderColumns(ctx, gen.ReorderColumnsParams{Position: int32(100000 + i), ID: c, ProjectID: pid}); err != nil {
			return err
		}
	}
	for i, raw := range ids {
		c, err := id(raw)
		if err != nil {
			return err
		}
		if err := q.ReorderColumns(ctx, gen.ReorderColumnsParams{Position: int32(i), ID: c, ProjectID: pid}); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) CountColumns(ctx context.Context, projectID string) (int, error) {
	q, err := r.q(ctx)
	if err != nil {
		return 0, err
	}
	pid, err := id(projectID)
	if err != nil {
		return 0, err
	}
	n, err := q.CountColumns(ctx, pid)
	return int(n), err
}

// FirstColumnForStatus returns the first column, by position, bound to a
// status. A board without one is not found.
func (r *Repo) FirstColumnForStatus(ctx context.Context, projectID, statusKey string) (domain.Column, error) {
	q, err := r.q(ctx)
	if err != nil {
		return domain.Column{}, err
	}
	pid, err := id(projectID)
	if err != nil {
		return domain.Column{}, err
	}
	row, err := q.FirstColumnForStatus(ctx, gen.FirstColumnForStatusParams{ProjectID: pid, StatusKey: &statusKey})
	return columnOf(row), wrap(err, "column")
}
