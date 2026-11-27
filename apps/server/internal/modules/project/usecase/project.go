package usecase

import (
	"context"
	"errors"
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
	cols := make([]domain.Column, 0, len(domain.DefaultColumns))
	for i, def := range domain.DefaultColumns {
		key := ""
		name := def.Name
		if in.Columns != nil {
			// Custom names stay free-name columns.
			if i >= len(in.Columns) {
				break
			}
			name, key = in.Columns[i], ""
		} else {
			key = def.StatusKey
		}
		c, err := domain.NewColumn(domain.NewColumnInput{ProjectID: proj.ID, Name: name, Position: i, StatusKey: key}, newID(), now)
		if err != nil {
			return domain.Project{}, nil, err
		}
		cols = append(cols, c)
	}
	var stored domain.Project
	out := make([]domain.Column, 0, len(cols))
	err = s.d.Tx.Do(ctx, func(ctx context.Context) error {
		var err error
		if stored, err = s.d.Repo.InsertProject(ctx, proj); err != nil {
			return err
		}
		for _, c := range cols {
			sc, err := s.d.Repo.InsertColumn(ctx, c)
			if err != nil {
				return err
			}
			out = append(out, sc)
		}
		return nil
	})
	if err != nil {
		return domain.Project{}, nil, err
	}
	return stored, out, nil
}

// List returns the workspace's live boards, optionally filtered by status.
func (s *Service) List(ctx context.Context, p app.Principal, status domain.Status, archived string, withCounts bool) ([]domain.Project, error) {
	if status != "" && !status.Valid() {
		return nil, invalid("status %q is not valid", status)
	}
	switch archived {
	case "", "active", "archived", "all":
	default:
		return nil, invalid("archived must be active, archived or all")
	}
	items, err := s.d.Repo.ListProjects(ctx, p.WorkspaceID, status, archived)
	if err != nil {
		return nil, err
	}
	if p.Role != app.RoleGuest {
		return s.maybeCounts(ctx, p, items, withCounts)
	}
	// F1: a guest sees only boards that hold their own work. With neither
	// port the list is empty: a missing task or helpdesk module must never
	// let every board through.
	ids, err := s.guestBoards(ctx, p)
	if err != nil {
		return nil, err
	}
	ok := make(map[string]bool, len(ids))
	for _, id := range ids {
		ok[id] = true
	}
	out := make([]domain.Project, 0, len(items))
	for _, item := range items {
		if ok[item.ID] {
			out = append(out, item)
		}
	}
	return s.maybeCounts(ctx, p, out, withCounts)
}

// Get returns one board with its columns.
func (s *Service) Get(ctx context.Context, p app.Principal, id string) (domain.Project, []domain.Column, error) {
	if !validID(id) {
		return domain.Project{}, nil, notFound("project", id)
	}
	proj, err := s.d.Repo.GetProject(ctx, p.WorkspaceID, id)
	if err != nil {
		return domain.Project{}, nil, err
	}
	if err := s.checkGuest(ctx, p, proj); err != nil {
		return domain.Project{}, nil, err
	}
	cols, err := s.d.Repo.ListColumns(ctx, proj.ID)
	if err != nil {
		return domain.Project{}, nil, err
	}
	counted, err := s.withCounts(ctx, p, []domain.Project{proj})
	if err != nil {
		return domain.Project{}, nil, err
	}
	return counted[0], cols, nil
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
	proj, err := s.manageable(ctx, p, id)
	if err != nil {
		return domain.Project{}, err
	}
	if proj.ArchivedAt != nil {
		return domain.Project{}, fmt.Errorf("project %q is archived; restore it first: %w", id, app.ErrConflict)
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

// Archive soft-deletes a board: owner, admin or creator only. Archiving an
// archived board succeeds with no change.
func (s *Service) Archive(ctx context.Context, p app.Principal, id string) error {
	if !validID(id) {
		return notFound("project", id)
	}
	if _, err := s.manageable(ctx, p, id); err != nil {
		return err
	}
	return s.d.Repo.ArchiveProject(ctx, p.WorkspaceID, id, s.clock())
}

// Restore brings an archived board back: owner, admin or creator only. It is
// idempotent, so restoring an active board succeeds.
func (s *Service) Restore(ctx context.Context, p app.Principal, id string) error {
	if !validID(id) {
		return notFound("project", id)
	}
	if _, err := s.manageable(ctx, p, id); err != nil {
		return err
	}
	return s.d.Repo.RestoreProject(ctx, p.WorkspaceID, id, s.clock())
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

// checkGuest hides from a guest a board without their own work (F1).
func (s *Service) checkGuest(ctx context.Context, p app.Principal, proj domain.Project) error {
	if p.Role != app.RoleGuest {
		return nil
	}
	ids, err := s.guestBoards(ctx, p)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if id == proj.ID {
			return nil
		}
	}
	return notFound("project", proj.ID)
}

// maybeCounts fills counts only when asked, so the default list stays cheap.
func (s *Service) maybeCounts(ctx context.Context, p app.Principal, items []domain.Project, withCounts bool) ([]domain.Project, error) {
	if !withCounts {
		return items, nil
	}
	return s.withCounts(ctx, p, items)
}

// guestBoards is the union of the boards a guest works on (own tasks) and the
// boards that hold tickets they opened (F1, P5).
func (s *Service) guestBoards(ctx context.Context, p app.Principal) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	if s.d.Members != nil {
		ids, err := s.d.Members.ProjectsForUser(ctx, p.WorkspaceID, p.UserID)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	if s.d.TicketMembers != nil {
		ids, err := s.d.TicketMembers.ProjectsWithUserTickets(ctx, p.WorkspaceID, p.UserID)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out, nil
}

// FirstColumnForStatus returns the first column, by position, bound to a
// status. found is false when the board has none.
func (s *Service) FirstColumnForStatus(ctx context.Context, workspaceID, projectID, statusKey string) (domain.Column, bool, error) {
	if _, err := s.LookupProject(ctx, workspaceID, projectID); err != nil {
		return domain.Column{}, false, err
	}
	c, err := s.d.Repo.FirstColumnForStatus(ctx, projectID, statusKey)
	if err != nil {
		if errors.Is(err, app.ErrNotFound) {
			return domain.Column{}, false, nil
		}
		return domain.Column{}, false, err
	}
	return c, true, nil
}
