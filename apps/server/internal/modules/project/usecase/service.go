package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/domain"
)

// Deps are the ports a Service needs. Events may be nil in tests.
type Deps struct {
	Tx    app.TxManager
	Repo  Repository
	Log   *slog.Logger
	Now   func() time.Time
	Roles Permissions
	Cards Cards
	// Members answers which boards a user works on; it filters what a guest sees.
	Members app.ProjectMembership
	// Counter counts the cards a user may see; nil counts nothing.
	Counter app.ProjectTaskCounter
	// Tickets counts the tickets a user may see; nil counts nothing.
	Tickets app.ProjectTicketCounter
}

// Service holds the project board flows. Every method takes the Principal and
// reads the workspace from it only.
type Service struct {
	d Deps
}

// New builds a Service.
func New(d Deps) *Service {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Service{d: d}
}

func (s *Service) clock() time.Time { return s.d.Now().UTC().Truncate(time.Microsecond) }

func newID() string { return uuid.Must(uuid.NewV7()).String() }

func validID(v string) bool {
	_, err := uuid.Parse(v)
	return err == nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf(format+": %w", append(args, app.ErrInvalid)...)
}

func notFound(what, id string) error {
	return fmt.Errorf("%s %q: %w", what, id, app.ErrNotFound)
}

// canCreate reports whether the caller may create a project: everyone but a
// guest (SRS P-8).
func (s *Service) canCreate(p app.Principal) bool { return p.Role != app.RoleGuest }

// canManage reports whether the caller may change a project: the workspace
// owner or admin, or the project's creator (SRS P-8).
func (s *Service) canManage(p app.Principal, proj domain.Project) bool {
	if p.Role == app.RoleOwner || p.Role == app.RoleAdmin {
		return true
	}
	return proj.CreatedBy != "" && proj.CreatedBy == p.UserID
}

// live returns the project when it exists, is not archived and the caller may
// manage it, else the matching contract error.
func (s *Service) managed(ctx context.Context, p app.Principal, id string) (domain.Project, error) {
	proj, err := s.d.Repo.GetProject(ctx, p.WorkspaceID, id)
	if err != nil {
		return domain.Project{}, err
	}
	if proj.ArchivedAt != nil {
		return domain.Project{}, notFound("project", id)
	}
	if !s.canManage(p, proj) {
		return domain.Project{}, fmt.Errorf("project %q: %w", id, app.ErrForbidden)
	}
	return proj, nil
}

// manageable returns the project when it exists and the caller may manage it,
// archived or not; archive and restore need this so both are idempotent.
func (s *Service) manageable(ctx context.Context, p app.Principal, id string) (domain.Project, error) {
	proj, err := s.d.Repo.GetProject(ctx, p.WorkspaceID, id)
	if err != nil {
		return domain.Project{}, err
	}
	if !s.canManage(p, proj) {
		return domain.Project{}, fmt.Errorf("project %q: %w", id, app.ErrForbidden)
	}
	return proj, nil
}

// readable returns the project when it exists and is not archived.
func (s *Service) readable(ctx context.Context, p app.Principal, id string) (domain.Project, error) {
	proj, err := s.d.Repo.GetProject(ctx, p.WorkspaceID, id)
	if err != nil {
		return domain.Project{}, err
	}
	if proj.ArchivedAt != nil {
		return domain.Project{}, notFound("project", id)
	}
	return proj, nil
}

// withCounts fills TaskCount for the projects from the task module, which
// counts only cards in channels the user can read.
func (s *Service) withCounts(ctx context.Context, p app.Principal, items []domain.Project) ([]domain.Project, error) {
	if s.d.Counter == nil || len(items) == 0 {
		return items, nil
	}
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	counts, err := s.d.Counter.CountProjectTasks(ctx, p.WorkspaceID, p.UserID, ids)
	if err != nil {
		return nil, err
	}
	tickets := map[string]int{}
	if s.d.Tickets != nil {
		if tickets, err = s.d.Tickets.CountProjectTickets(ctx, p.WorkspaceID, p.UserID, p.Role == app.RoleOwner || p.Role == app.RoleAdmin, ids); err != nil {
			return nil, err
		}
	}
	for i := range items {
		items[i].TaskCount = counts[items[i].ID]
		items[i].TicketCount = tickets[items[i].ID]
	}
	return items, nil
}
