package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/domain"
)

// CreateProjectInput is what a caller chooses when creating a board.
type CreateProjectInput struct {
	Name        string
	Description string
	Status      domain.Status
	DueAt       *time.Time
	// Columns overrides the default three columns; nil means the defaults.
	Columns []string
}

// Create stores a board and its columns. The workspace and creator come from
// the Principal. A new board without explicit columns starts with "To do",
// "In progress" and "Done" (free-name, no status key).
func (s *Service) Create(ctx context.Context, p app.Principal, in CreateProjectInput) (domain.Project, []domain.Column, error) {
	if !s.canCreate(p) {
		return domain.Project{}, nil, fmt.Errorf("create a project: %w", app.ErrForbidden)
	}
	now := s.clock()
	proj, err := domain.NewProject(domain.NewProjectInput{
		WorkspaceID: p.WorkspaceID, CreatedBy: p.UserID, Name: in.Name, Description: in.Description,
		Status: in.Status, DueAt: in.DueAt,
	}, newID(), now)
	if err != nil {
		return domain.Project{}, nil, err
	}
	names := in.Columns
	if names == nil {
		names = domain.DefaultColumnNames
	}
	cols := make([]domain.Column, 0, len(names))
	for i, name := range names {
		c, err := domain.NewColumn(domain.NewColumnInput{ProjectID: proj.ID, Name: name, Position: i}, newID(), now)
		if err != nil {
			return domain.Project{}, nil, err
		}
		cols = append(cols, c)
	}
	stored, err := s.d.Repo.InsertProject(ctx, proj)
	if err != nil {
		return domain.Project{}, nil, err
	}
	out := make([]domain.Column, 0, len(cols))
	for _, c := range cols {
		sc, err := s.d.Repo.InsertColumn(ctx, c)
		if err != nil {
			return domain.Project{}, nil, err
		}
		out = append(out, sc)
	}
	return stored, out, nil
}

// List returns the workspace's live boards, optionally filtered by status.
func (s *Service) List(ctx context.Context, p app.Principal, status domain.Status) ([]domain.Project, error) {
	if status != "" && !status.Valid() {
		return nil, invalid("status %q is not valid", status)
	}
	return s.d.Repo.ListProjects(ctx, p.WorkspaceID, status)
}

// Get returns one board with its columns.
func (s *Service) Get(ctx context.Context, p app.Principal, id string) (domain.Project, []domain.Column, error) {
	if !validID(id) {
		return domain.Project{}, nil, notFound("project", id)
	}
	proj, err := s.readable(ctx, p, id)
	if err != nil {
		return domain.Project{}, nil, err
	}
	cols, err := s.d.Repo.ListColumns(ctx, proj.ID)
	if err != nil {
		return domain.Project{}, nil, err
	}
	return proj, cols, nil
}

// PatchProjectInput carries optional fields; nil means unchanged.
type PatchProjectInput struct {
	Name        *string
	Description *string
	Status      *domain.Status
	DueAt       *time.Time
	ClearDue    bool
}

// Patch edits a board: owner, admin or creator only.
func (s *Service) Patch(ctx context.Context, p app.Principal, id string, in PatchProjectInput) (domain.Project, error) {
	if !validID(id) {
		return domain.Project{}, notFound("project", id)
	}
	proj, err := s.managed(ctx, p, id)
	if err != nil {
		return domain.Project{}, err
	}
	if in.Name != nil {
		name, err := domain.Rename(*in.Name)
		if err != nil {
			return domain.Project{}, err
		}
		proj.Name = name
	}
	if in.Description != nil {
		desc, err := domain.Describe(*in.Description)
		if err != nil {
			return domain.Project{}, err
		}
		proj.Description = desc
	}
	if in.Status != nil {
		if !in.Status.Valid() {
			return domain.Project{}, invalid("status %q is not valid", *in.Status)
		}
		proj.Status = *in.Status
	}
	if in.ClearDue {
		proj.DueAt = nil
	} else if in.DueAt != nil {
		proj.DueAt = in.DueAt
	}
	proj.UpdatedAt = s.clock()
	return s.d.Repo.UpdateProject(ctx, proj)
}

// Archive soft-deletes a board: owner, admin or creator only.
func (s *Service) Archive(ctx context.Context, p app.Principal, id string) error {
	if !validID(id) {
		return notFound("project", id)
	}
	if _, err := s.managed(ctx, p, id); err != nil {
		return err
	}
	return s.d.Repo.ArchiveProject(ctx, p.WorkspaceID, id, s.clock())
}

// LookupProject returns a board by ID for other modules. It does not check a
// caller's permissions: the caller already scoped the workspace and the card
// move is checked against task edit rights.
func (s *Service) LookupProject(ctx context.Context, workspaceID, id string) (domain.Project, error) {
	if !validID(id) || !validID(workspaceID) {
		return domain.Project{}, notFound("project", id)
	}
	proj, err := s.d.Repo.GetProject(ctx, workspaceID, id)
	if err != nil {
		return domain.Project{}, err
	}
	if proj.ArchivedAt != nil {
		return domain.Project{}, notFound("project", id)
	}
	return proj, nil
}

// LookupColumn returns a board column by ID for other modules.
func (s *Service) LookupColumn(ctx context.Context, workspaceID, projectID, columnID string) (domain.Column, error) {
	proj, err := s.LookupProject(ctx, workspaceID, projectID)
	if err != nil {
		return domain.Column{}, err
	}
	if !validID(columnID) {
		return domain.Column{}, notFound("column", columnID)
	}
	return s.d.Repo.GetColumn(ctx, proj.ID, columnID)
}
