package usecase_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/domain"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/usecase"
)

// boards accepts every project and column the tests use.
type boards struct {
	missingProject string
	missingColumn  string
	keys           map[string]string
	firsts         map[string]string
}

func (b boards) Project(_ context.Context, _, projectID string) error {
	if projectID == b.missingProject {
		return app.ErrNotFound
	}
	return nil
}

func (b boards) Column(_ context.Context, _, _, columnID string) (usecase.BoardColumn, error) {
	if columnID == b.missingColumn {
		return usecase.BoardColumn{}, app.ErrNotFound
	}
	return usecase.BoardColumn{ID: columnID, StatusKey: b.keys[columnID]}, nil
}

func (b boards) FirstColumnForStatus(_ context.Context, _, _, statusKey string) (usecase.BoardColumn, bool, error) {
	id, ok := b.firsts[statusKey]
	if !ok {
		return usecase.BoardColumn{}, false, nil
	}
	return usecase.BoardColumn{ID: id, StatusKey: statusKey}, true, nil
}

const (
	projectID = "0193f0f0-0000-7000-8000-0000000000c1"
	colA      = "0193f0f0-0000-7000-8000-0000000000c2"
	colB      = "0193f0f0-0000-7000-8000-0000000000c3"
	colGone   = "0193f0f0-0000-7000-8000-0000000000c4"
)

func TestMoveCardAcrossColumnsShiftsOrder(t *testing.T) {
	e := newEnv(t)
	e.build()
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Boards: boards{missingColumn: colGone}, Cards: e.cards, Events: e.events,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	ctx := context.Background()
	ch := "0193f0f0-0000-7000-8000-0000000000d1"
	e.channels.allow(ch, alice, bob, admin)
	one := e.create(asAlice, usecase.CreateInput{ChannelID: ch, Title: "one"})
	two := e.create(asAlice, usecase.CreateInput{ChannelID: ch, Title: "two"})
	three := e.create(asAlice, usecase.CreateInput{ChannelID: ch, Title: "three"})
	for _, id := range []string{one.ID, two.ID, three.ID} {
		task, _ := e.repo.Get(ctx, ws, id)
		task.ProjectID, task.ProjectColumnID = projectID, colA
		if _, err := e.repo.Update(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.uc.MoveCard(ctx, asAlice, two.ID, colB, 0); err != nil {
		t.Fatalf("move: %v", err)
	}
	got, _ := e.repo.ListCardsInColumn(ctx, ws, projectID, colB)
	if len(got) != 1 || got[0].ID != two.ID {
		t.Fatalf("column B = %+v", got)
	}
	if want := []string{one.ID, three.ID}; len(gotFor(t, e, colA)) != 2 || gotFor(t, e, colA)[0].ID != want[0] || gotFor(t, e, colA)[1].ID != want[1] {
		t.Fatalf("column A order = %v", gotFor(t, e, colA))
	}
	if _, err := e.uc.MoveCard(ctx, asAlice, three.ID, colB, 0); err != nil {
		t.Fatal(err)
	}
	got, _ = e.repo.ListCardsInColumn(ctx, ws, projectID, colB)
	if len(got) != 2 || got[0].ID != three.ID {
		t.Fatalf("insert at front = %+v", got)
	}
}

func TestMoveCardChecksPermissionAndBoard(t *testing.T) {
	e := newEnv(t)
	e.build()
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Boards: boards{missingColumn: colGone}, Events: e.events,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	ctx := context.Background()
	ch := "0193f0f0-0000-7000-8000-0000000000d2"
	e.channels.allow(ch, alice, bob, admin)
	task := e.create(asAlice, usecase.CreateInput{ChannelID: ch, Title: "one"})
	stored, _ := e.repo.Get(ctx, ws, task.ID)
	stored.ProjectID, stored.ProjectColumnID = projectID, colA
	if _, err := e.repo.Update(ctx, stored); err != nil {
		t.Fatal(err)
	}
	if _, err := e.uc.MoveCard(ctx, asBob, task.ID, colB, 0); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("err = %v, want forbidden", err)
	}
	if _, err := e.uc.MoveCard(ctx, asAlice, task.ID, colGone, 0); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}

func gotFor(t *testing.T, e *env, column string) []domain.Task {
	t.Helper()
	got, err := e.repo.ListCardsInColumn(context.Background(), ws, projectID, column)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestMoveCardFollowsBoundColumnStatus(t *testing.T) {
	e := newEnv(t)
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Boards: boards{keys: map[string]string{colB: "doing"}}, Events: e.events,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	ctx := context.Background()
	channel := "0193f0f0-0000-7000-8000-0000000000d3"
	e.channels.allow(channel, alice, bob, admin)
	task := e.create(asAlice, usecase.CreateInput{ChannelID: channel, Title: "one"})
	stored, _ := e.repo.Get(ctx, ws, task.ID)
	stored.ProjectID, stored.ProjectColumnID, stored.Status = projectID, colA, domain.StatusTodo
	_, _ = e.repo.Update(ctx, stored)
	got, err := e.uc.MoveCard(ctx, asAlice, task.ID, colB, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.StatusDoing {
		t.Fatalf("status = %s, want doing", got.Status)
	}
	_ = e.uc.MoveCard
}

func TestUpdateStatusMovesCardToFirstBoundColumn(t *testing.T) {
	e := newEnv(t)
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Boards: boards{firsts: map[string]string{"done": colB}}, Events: e.events,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	ctx := context.Background()
	channel := "0193f0f0-0000-7000-8000-0000000000d4"
	e.channels.allow(channel, alice, bob, admin)
	task := e.create(asAlice, usecase.CreateInput{ChannelID: channel, Title: "one"})
	stored, _ := e.repo.Get(ctx, ws, task.ID)
	stored.ProjectID, stored.ProjectColumnID, stored.Status = projectID, colA, domain.StatusTodo
	_, _ = e.repo.Update(ctx, stored)
	done := domain.StatusDone
	got, err := e.uc.Update(ctx, asAlice, task.ID, domain.Patch{Status: &done})
	if err != nil {
		t.Fatal(err)
	}
	if got.ProjectColumnID != colB || got.Status != domain.StatusDone {
		t.Fatalf("card = %s/%s, want %s/done", got.ProjectColumnID, got.Status, colB)
	}
}

func TestUpdateRejectsStatusThatDisagreesWithColumn(t *testing.T) {
	e := newEnv(t)
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Boards: boards{keys: map[string]string{colB: "doing"}}, Events: e.events,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	ctx := context.Background()
	channel := "0193f0f0-0000-7000-8000-0000000000d5"
	e.channels.allow(channel, alice, bob, admin)
	task := e.create(asAlice, usecase.CreateInput{ChannelID: channel, Title: "one"})
	stored, _ := e.repo.Get(ctx, ws, task.ID)
	stored.ProjectID, stored.ProjectColumnID = projectID, colA
	_, _ = e.repo.Update(ctx, stored)
	done := domain.StatusDone
	_, err := e.uc.Update(ctx, asAlice, task.ID, domain.Patch{ColumnSet: true, ColumnID: colB, Status: &done})
	if !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("err = %v, want invalid", err)
	}
}

func TestMoveCardsSyncsTargetStatus(t *testing.T) {
	e := newEnv(t)
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Boards: boards{keys: map[string]string{colB: "done"}}, Events: e.events,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	ctx := context.Background()
	channel := "0193f0f0-0000-7000-8000-0000000000d6"
	e.channels.allow(channel, alice, bob, admin)
	task := e.create(asAlice, usecase.CreateInput{ChannelID: channel, Title: "one"})
	stored, _ := e.repo.Get(ctx, ws, task.ID)
	stored.ProjectID, stored.ProjectColumnID, stored.Status = projectID, colA, domain.StatusTodo
	_, _ = e.repo.Update(ctx, stored)
	if err := e.uc.MoveCards(ctx, ws, projectID, colA, colB, alice); err != nil {
		t.Fatal(err)
	}
	got, _ := e.repo.Get(ctx, ws, task.ID)
	if got.Status != domain.StatusDone || got.ProjectColumnID != colB {
		t.Fatalf("card = %s/%s", got.ProjectColumnID, got.Status)
	}
}

func TestMoveCardToUnboundColumnKeepsStatus(t *testing.T) {
	e := newEnv(t)
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Boards: boards{}, Events: e.events,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	ctx := context.Background()
	channel := "0193f0f0-0000-7000-8000-0000000000d7"
	e.channels.allow(channel, alice, bob, admin)
	task := e.create(asAlice, usecase.CreateInput{ChannelID: channel, Title: "one"})
	stored, _ := e.repo.Get(ctx, ws, task.ID)
	stored.ProjectID, stored.ProjectColumnID, stored.Status = projectID, colA, domain.StatusDoing
	_, _ = e.repo.Update(ctx, stored)
	got, err := e.uc.MoveCard(ctx, asAlice, task.ID, colB, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.StatusDoing {
		t.Fatalf("status = %s, want doing", got.Status)
	}
}

func TestUpdateStatusWithoutBoundColumnKeepsColumn(t *testing.T) {
	e := newEnv(t)
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Boards: boards{}, Events: e.events,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	ctx := context.Background()
	channel := "0193f0f0-0000-7000-8000-0000000000d8"
	e.channels.allow(channel, alice, bob, admin)
	task := e.create(asAlice, usecase.CreateInput{ChannelID: channel, Title: "one"})
	stored, _ := e.repo.Get(ctx, ws, task.ID)
	stored.ProjectID, stored.ProjectColumnID = projectID, colA
	_, _ = e.repo.Update(ctx, stored)
	done := domain.StatusDone
	got, err := e.uc.Update(ctx, asAlice, task.ID, domain.Patch{Status: &done})
	if err != nil {
		t.Fatal(err)
	}
	if got.ProjectColumnID != colA || got.Status != domain.StatusDone {
		t.Fatalf("card = %s/%s, want %s/done", got.ProjectColumnID, got.Status, colA)
	}
}

func TestCreateInBoundColumnUsesItsStatus(t *testing.T) {
	e := newEnv(t)
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Boards: boards{keys: map[string]string{colB: "doing"}}, Events: e.events,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	channel := "0193f0f0-0000-7000-8000-0000000000d9"
	e.channels.allow(channel, alice, bob, admin)
	got := e.create(asAlice, usecase.CreateInput{ChannelID: channel, Title: "one", ProjectID: projectID, ProjectColumnID: colB})
	if got.Status != domain.StatusDoing || got.ProjectColumnID != colB {
		t.Fatalf("created = %s/%s", got.ProjectColumnID, got.Status)
	}
}

func TestLinkUnboundTaskToProjectAndColumn(t *testing.T) {
	e := newEnv(t)
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Boards: boards{keys: map[string]string{colB: "doing"}}, Events: e.events,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	ctx := context.Background()
	channel := "0193f0f0-0000-7000-8000-0000000000da"
	e.channels.allow(channel, alice, bob, admin)
	task := e.create(asAlice, usecase.CreateInput{ChannelID: channel, Title: "one"})
	got, err := e.uc.Update(ctx, asAlice, task.ID, domain.Patch{
		ProjectSet: true, ProjectID: projectID, ColumnSet: true, ColumnID: colB,
	})
	if err != nil {
		t.Fatalf("link from a task sheet: %v", err)
	}
	if got.ProjectID != projectID || got.ProjectColumnID != colB || got.Status != domain.StatusDoing {
		t.Fatalf("linked = %s/%s/%s", got.ProjectID, got.ProjectColumnID, got.Status)
	}
}
