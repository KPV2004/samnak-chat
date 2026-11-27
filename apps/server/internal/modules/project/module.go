// Package project owns project boards: boards with free-name columns and the
// cards that move between them (SRS P-1..P-11). Other modules use ProjectLookup
// through Services; there is no shared table access.
package project

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	httpadapter "github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/adapter/http"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/adapter/postgres"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/migrations"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/usecase"
)

// Migrations is the goose migration set of this module.
var Migrations = migrations.FS

// Module is the project module. It is optional: with it off the app has no
// boards (PLT-11).
type Module struct {
	services *app.Services
	uc       *usecase.Service
}

var _ app.Module = (*Module)(nil)

func New() *Module { return &Module{} }

func (*Module) Name() string { return "project" }

func (*Module) Requires() []string { return nil }

// Provide exposes ProjectLookup so the task module can validate a card's
// board and column.
func (m *Module) Provide(s *app.Services) {
	app.Provide[ProjectLookup](s, lookup{m: m})
}

// Init builds the use cases. It does no I/O.
func (m *Module) Init(d *app.Deps) error {
	m.services = d.Services
	pool, _ := d.Platform["db"].(*pgxpool.Pool)
	deps := usecase.Deps{Tx: d.Tx, Repo: postgres.New(pool), Log: d.Logger}
	if cards, ok := app.Lookup[app.ProjectCards](d.Services); ok {
		deps.Cards = cards
	}
	if members, ok := app.Lookup[app.ProjectMembership](d.Services); ok {
		deps.Members = members
	}
	if counter, ok := app.Lookup[app.ProjectTaskCounter](d.Services); ok {
		deps.Counter = counter
	}
	if tickets, ok := app.Lookup[app.ProjectTicketCounter](d.Services); ok {
		deps.Tickets = tickets
	}
	if members, ok := app.Lookup[app.ProjectTicketMembership](d.Services); ok {
		deps.TicketMembers = members
	}
	m.uc = usecase.New(deps)
	return nil
}

func (m *Module) Routes(api huma.API) {
	httpadapter.New(m.uc, nil).Register(api, m.services)
}

// Project is what ProjectLookup returns: the few fields another module needs.
type Project struct {
	ID          string
	WorkspaceID string
	Archived    bool
}

// Column is one column as the lookup reports it.
type Column struct {
	ID        string
	ProjectID string
	Position  int
	StatusKey string
}

// ProjectLookup answers whether a board and a column exist in the workspace.
// The task module uses it so a card cannot point at a missing board.
type ProjectLookup interface {
	Project(ctx context.Context, workspaceID, projectID string) (Project, error)
	Column(ctx context.Context, workspaceID, projectID, columnID string) (Column, error)
	// FirstColumnForStatus returns the first column, by position, bound to a
	// status; found is false when the board has none.
	FirstColumnForStatus(ctx context.Context, workspaceID, projectID, statusKey string) (Column, bool, error)
}

// lookup resolves the use case on every call: Provide runs before Init.
type lookup struct{ m *Module }

func (l lookup) Project(ctx context.Context, workspaceID, projectID string) (Project, error) {
	p, err := l.m.uc.LookupProject(ctx, workspaceID, projectID)
	if err != nil {
		return Project{}, err
	}
	return Project{ID: p.ID, WorkspaceID: p.WorkspaceID, Archived: p.ArchivedAt != nil}, nil
}

func (l lookup) Column(ctx context.Context, workspaceID, projectID, columnID string) (Column, error) {
	c, err := l.m.uc.LookupColumn(ctx, workspaceID, projectID, columnID)
	if err != nil {
		return Column{}, err
	}
	return Column{ID: c.ID, ProjectID: c.ProjectID, Position: c.Position, StatusKey: c.StatusKey}, nil
}

// Subscribe listens to nothing: the board module publishes no events yet.
func (m *Module) Subscribe(app.EventBus) {}

func (l lookup) FirstColumnForStatus(ctx context.Context, workspaceID, projectID, statusKey string) (Column, bool, error) {
	c, found, err := l.m.uc.FirstColumnForStatus(ctx, workspaceID, projectID, statusKey)
	if err != nil || !found {
		return Column{}, found, err
	}
	return Column{ID: c.ID, ProjectID: c.ProjectID, Position: c.Position, StatusKey: c.StatusKey}, true, nil
}
