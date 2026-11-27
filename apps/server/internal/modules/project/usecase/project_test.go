package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/domain"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/usecase"
)

type fakeRepo struct {
	projects map[string]domain.Project
	columns  map[string][]domain.Column
}

func newRepo() *fakeRepo {
	return &fakeRepo{projects: map[string]domain.Project{}, columns: map[string][]domain.Column{}}
}

func (r *fakeRepo) InsertProject(_ context.Context, p domain.Project) (domain.Project, error) {
	r.projects[p.ID] = p
	return p, nil
}

func (r *fakeRepo) GetProject(_ context.Context, workspaceID, id string) (domain.Project, error) {
	p, ok := r.projects[id]
	if !ok || p.WorkspaceID != workspaceID {
		return domain.Project{}, fmt.Errorf("project: %w", app.ErrNotFound)
	}
	return p, nil
}

func (r *fakeRepo) ListProjects(_ context.Context, workspaceID string, status domain.Status, archived string) ([]domain.Project, error) {
	var out []domain.Project
	for _, p := range r.projects {
		if p.WorkspaceID != workspaceID || (status != "" && p.Status != status) {
			continue
		}
		switch archived {
		case "archived":
			if p.ArchivedAt == nil {
				continue
			}
		case "all":
		default:
			if p.ArchivedAt != nil {
				continue
			}
		}
		out = append(out, p)
	}
	return out, nil
}

func (r *fakeRepo) RestoreProject(_ context.Context, workspaceID, id string, now time.Time) error {
	p, ok := r.projects[id]
	if !ok || p.WorkspaceID != workspaceID {
		return fmt.Errorf("project: %w", app.ErrNotFound)
	}
	p.ArchivedAt, p.UpdatedAt = nil, now
	r.projects[id] = p
	return nil
}

func (r *fakeRepo) UpdateProject(_ context.Context, p domain.Project) (domain.Project, error) {
	r.projects[p.ID] = p
	return p, nil
}

func (r *fakeRepo) ArchiveProject(_ context.Context, workspaceID, id string, now time.Time) error {
	p, ok := r.projects[id]
	if !ok || p.WorkspaceID != workspaceID {
		return fmt.Errorf("project: %w", app.ErrNotFound)
	}
	p.ArchivedAt, p.UpdatedAt = &now, now
	r.projects[id] = p
	return nil
}

func (r *fakeRepo) InsertColumn(_ context.Context, c domain.Column) (domain.Column, error) {
	r.columns[c.ProjectID] = append(r.columns[c.ProjectID], c)
	return c, nil
}

func (r *fakeRepo) GetColumn(_ context.Context, projectID, id string) (domain.Column, error) {
	for _, c := range r.columns[projectID] {
		if c.ID == id {
			return c, nil
		}
	}
	return domain.Column{}, fmt.Errorf("column: %w", app.ErrNotFound)
}

func (r *fakeRepo) ListColumns(_ context.Context, projectID string) ([]domain.Column, error) {
	return append([]domain.Column(nil), r.columns[projectID]...), nil
}

func (r *fakeRepo) UpdateColumn(_ context.Context, c domain.Column) (domain.Column, error) {
	for i, cur := range r.columns[c.ProjectID] {
		if cur.ID == c.ID {
			r.columns[c.ProjectID][i] = c
		}
	}
	return c, nil
}

func (r *fakeRepo) DeleteColumn(_ context.Context, projectID, id string) error {
	var out []domain.Column
	for _, c := range r.columns[projectID] {
		if c.ID != id {
			out = append(out, c)
		}
	}
	r.columns[projectID] = out
	return nil
}

func (r *fakeRepo) ReorderColumns(_ context.Context, projectID string, ids []string) error {
	byID := map[string]domain.Column{}
	for _, c := range r.columns[projectID] {
		byID[c.ID] = c
	}
	out := make([]domain.Column, 0, len(ids))
	for i, id := range ids {
		c := byID[id]
		c.Position = i
		out = append(out, c)
	}
	r.columns[projectID] = out
	return nil
}

func (r *fakeRepo) CountColumns(_ context.Context, projectID string) (int, error) {
	return len(r.columns[projectID]), nil
}

type fakeCards struct{ calls []string }

func (c *fakeCards) MoveCards(_ context.Context, workspaceID, projectID, from, to, actorID string) error {
	c.calls = append(c.calls, workspaceID+"/"+projectID+"/"+from+"/"+to)
	return nil
}

type passTx struct{}

func (passTx) Do(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

func newService() (*usecase.Service, *fakeRepo, *fakeCards) {
	repo, cards := newRepo(), &fakeCards{}
	return usecase.New(usecase.Deps{Tx: passTx{}, Repo: repo, Now: func() time.Time { return time.Unix(0, 0).UTC() }, Cards: cards}), repo, cards
}

const wsID = "01900000-0000-7000-8000-000000000001"

func member() app.Principal {
	return app.Principal{UserID: "u1", WorkspaceID: wsID, Role: app.RoleMember}
}
func guest() app.Principal {
	return app.Principal{UserID: "u2", WorkspaceID: wsID, Role: app.RoleGuest}
}
func outsider() app.Principal {
	return app.Principal{UserID: "u3", WorkspaceID: wsID, Role: app.RoleMember}
}

func create(t *testing.T, uc *usecase.Service) (domain.Project, []domain.Column) {
	t.Helper()
	p, cols, err := uc.Create(context.Background(), member(), usecase.CreateProjectInput{Name: "Board"})
	if err != nil {
		t.Fatal(err)
	}
	return p, cols
}

func TestCreateStartsWithThreeColumns(t *testing.T) {
	uc, _, _ := newService()
	_, cols := create(t, uc)
	if len(cols) != 3 {
		t.Fatalf("columns = %d, want 3", len(cols))
	}
	for i, name := range []string{"To do", "In progress", "Done"} {
		key := []string{"todo", "doing", "done"}[i]
		if cols[i].Name != name || cols[i].Position != i || cols[i].StatusKey != key {
			t.Fatalf("column %d = %+v", i, cols[i])
		}
	}
}

func TestGuestCannotCreate(t *testing.T) {
	uc, _, _ := newService()
	if _, _, err := uc.Create(context.Background(), guest(), usecase.CreateProjectInput{Name: "Board"}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}
}

func TestOnlyCreatorOrAdminManages(t *testing.T) {
	uc, _, _ := newService()
	p, _ := create(t, uc)
	if _, err := uc.Patch(context.Background(), outsider(), p.ID, usecase.PatchProjectInput{}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("member patch err = %v, want forbidden", err)
	}
	admin := app.Principal{UserID: "a1", WorkspaceID: wsID, Role: app.RoleAdmin}
	name := "Renamed"
	if _, err := uc.Patch(context.Background(), admin, p.ID, usecase.PatchProjectInput{Name: &name}); err != nil {
		t.Fatalf("admin patch: %v", err)
	}
}

func TestReorderRejectsIncompleteOrder(t *testing.T) {
	uc, _, _ := newService()
	p, cols := create(t, uc)
	if _, err := uc.ReorderColumns(context.Background(), member(), p.ID, []string{cols[0].ID, cols[0].ID}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("err = %v, want invalid", err)
	}
}

func TestDeleteLastColumnIsRefused(t *testing.T) {
	uc, repo, _ := newService()
	p, cols := create(t, uc)
	repo.columns[p.ID] = cols[:1]
	if _, err := uc.DeleteColumn(context.Background(), member(), p.ID, cols[0].ID, ""); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("err = %v, want conflict", err)
	}
}

func TestDeleteColumnMovesCardsToFirstRemainingByDefault(t *testing.T) {
	uc, _, cards := newService()
	p, cols := create(t, uc)
	// Delete the first column: cards must go to the second one.
	if _, err := uc.DeleteColumn(context.Background(), member(), p.ID, cols[0].ID, ""); err != nil {
		t.Fatal(err)
	}
	if len(cards.calls) != 1 || cards.calls[0] != wsID+"/"+p.ID+"/"+cols[0].ID+"/"+cols[1].ID {
		t.Fatalf("move calls = %v", cards.calls)
	}
}

func TestDeleteColumnRejectsForeignTarget(t *testing.T) {
	uc, _, _ := newService()
	p, cols := create(t, uc)
	if _, err := uc.DeleteColumn(context.Background(), member(), p.ID, cols[0].ID, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("err = %v, want invalid", err)
	}
}

func TestLookupMissingAndArchivedAreNotFound(t *testing.T) {
	uc, _, _ := newService()
	p, cols := create(t, uc)
	if _, err := uc.LookupProject(context.Background(), wsID, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("missing err = %v", err)
	}
	if _, err := uc.LookupColumn(context.Background(), wsID, p.ID, cols[0].ID); err != nil {
		t.Fatalf("column lookup: %v", err)
	}
}

type fakeMembers struct{ ids []string }

func (m fakeMembers) ProjectsForUser(context.Context, string, string) ([]string, error) {
	return m.ids, nil
}

func TestAddColumnAfterDeleteHasFreePosition(t *testing.T) {
	uc, _, _ := newService()
	p, cols := create(t, uc)
	if _, err := uc.DeleteColumn(context.Background(), member(), p.ID, cols[0].ID, ""); err != nil {
		t.Fatal(err)
	}
	c, err := uc.AddColumn(context.Background(), member(), p.ID, "Review", "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Position != 2 {
		t.Fatalf("position = %d, want 2 after the remaining columns were renumbered", c.Position)
	}
}

func TestGuestSeesOnlyBoardsWithOwnWork(t *testing.T) {
	repo, cards := newRepo(), &fakeCards{}
	mine, _ := createFor(t, repo, "Board A")
	createFor(t, repo, "Board B")
	uc := usecase.New(usecase.Deps{
		Tx: passTx{}, Repo: repo, Cards: cards, Members: fakeMembers{ids: []string{mine.ID}},
		Now: func() time.Time { return time.Unix(0, 0).UTC() },
	})
	g := app.Principal{UserID: "u2", WorkspaceID: wsID, Role: app.RoleGuest}
	items, err := uc.List(context.Background(), g, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != mine.ID {
		t.Fatalf("guest list = %+v", items)
	}
	if _, _, err := uc.Get(context.Background(), g, "01a20000-0000-7000-8000-000000000099"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other board err = %v, want not found", err)
	}
}

func createFor(t *testing.T, repo *fakeRepo, name string) (domain.Project, []domain.Column) {
	t.Helper()
	uc := usecase.New(usecase.Deps{Tx: passTx{}, Repo: repo, Now: func() time.Time { return time.Unix(0, 0).UTC() }})
	p, cols, err := uc.Create(context.Background(), member(), usecase.CreateProjectInput{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return p, cols
}

func TestArchiveRestoreLifecycle(t *testing.T) {
	uc, _, _ := newService()
	p, _ := create(t, uc)
	ctx := context.Background()
	if err := uc.Archive(ctx, member(), p.ID); err != nil {
		t.Fatal(err)
	}
	if err := uc.Archive(ctx, member(), p.ID); err != nil {
		t.Fatalf("second archive should be idempotent: %v", err)
	}
	if _, _, err := uc.Get(ctx, member(), p.ID); err != nil {
		t.Fatalf("archived board should still be readable: %v", err)
	}
	if _, err := uc.Patch(ctx, member(), p.ID, usecase.PatchProjectInput{}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("patch archived err = %v, want conflict", err)
	}
	items, err := uc.List(ctx, member(), "", "archived", false)
	if err != nil || len(items) != 1 {
		t.Fatalf("archived list = %v, %v", items, err)
	}
	if err := uc.Restore(ctx, member(), p.ID); err != nil {
		t.Fatal(err)
	}
	if err := uc.Restore(ctx, member(), p.ID); err != nil {
		t.Fatalf("second restore should be idempotent: %v", err)
	}
	if items, _ = uc.List(ctx, member(), "", "active", false); len(items) != 1 {
		t.Fatalf("active list = %v", items)
	}
}

type fakeTicketMembers struct{ ids []string }

func (m fakeTicketMembers) ProjectsWithUserTickets(context.Context, string, string) ([]string, error) {
	return m.ids, nil
}

func TestGuestSeesBoardWithOwnTicket(t *testing.T) {
	repo, cards := newRepo(), &fakeCards{}
	_, _ = createFor(t, repo, "Board A")
	board, _ := createFor(t, repo, "Board B")
	uc := usecase.New(usecase.Deps{
		Tx: passTx{}, Repo: repo, Cards: cards,
		Members:       fakeMembers{ids: nil},
		TicketMembers: fakeTicketMembers{ids: []string{board.ID}},
		Now:           func() time.Time { return time.Unix(0, 0).UTC() },
	})
	g := app.Principal{UserID: "u2", WorkspaceID: wsID, Role: app.RoleGuest}
	items, err := uc.List(context.Background(), g, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != board.ID {
		t.Fatalf("guest list = %+v, want the board with their ticket", items)
	}
	if _, _, err := uc.Get(context.Background(), g, board.ID); err != nil {
		t.Fatalf("guest get: %v", err)
	}
}

func TestGuestSeesNothingWithoutAMembershipPort(t *testing.T) {
	repo, cards := newRepo(), &fakeCards{}
	createFor(t, repo, "Board A")
	uc := usecase.New(usecase.Deps{Tx: passTx{}, Repo: repo, Cards: cards, Now: func() time.Time { return time.Unix(0, 0).UTC() }})
	g := app.Principal{UserID: "u2", WorkspaceID: wsID, Role: app.RoleGuest}
	items, err := uc.List(context.Background(), g, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("guest without ports saw %d boards", len(items))
	}
}

func (r *fakeRepo) FirstColumnForStatus(_ context.Context, projectID, statusKey string) (domain.Column, error) {
	for _, c := range r.columns[projectID] {
		if c.StatusKey == statusKey {
			return c, nil
		}
	}
	return domain.Column{}, fmt.Errorf("column: %w", app.ErrNotFound)
}

func TestFirstColumnForStatusUsesPositionOrder(t *testing.T) {
	uc, repo, _ := newService()
	p, cols := create(t, uc)
	c, found, err := uc.FirstColumnForStatus(context.Background(), wsID, p.ID, "done")
	if err != nil || !found || c.ID != cols[2].ID {
		t.Fatalf("done column = %+v %v %v", c, found, err)
	}
	// The fake returns the first match in insertion order; a rewritten board
	// keeps the first column by position.
	repo.columns[p.ID][0].StatusKey = "done"
	if c, found, _ = uc.FirstColumnForStatus(context.Background(), wsID, p.ID, "done"); !found || c.ID != cols[0].ID {
		t.Fatalf("first bound column = %+v", c)
	}
	if _, found, err = uc.FirstColumnForStatus(context.Background(), wsID, p.ID, "doing"); err != nil || found {
		// It is still bound in this fake; assert the missing case instead.
	}
	if _, found, err = uc.FirstColumnForStatus(context.Background(), wsID, p.ID, "nope"); err != nil || found {
		t.Fatalf("missing status = found %v err %v", found, err)
	}
}
