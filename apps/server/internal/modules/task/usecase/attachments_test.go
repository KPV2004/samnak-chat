package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/domain"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/usecase"
)

type storage struct{}

func (storage) PresignPut(context.Context, string, string, int64, time.Duration) (app.PresignedRequest, error) {
	return app.PresignedRequest{URL: "http://put", Method: "PUT"}, nil
}
func (storage) PresignGet(context.Context, string, string, time.Duration) (app.PresignedRequest, error) {
	return app.PresignedRequest{URL: "http://get"}, nil
}
func (storage) Stat(context.Context, string) (int64, error) { return 10, nil }

func attachmentEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.uc = usecase.New(usecase.Deps{
		Tx: e.tx, Repo: e.repo, Channels: e.channels, Members: e.members, Directory: e.dir,
		Cards: e.cards, Events: e.events, Storage: storage{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return e.now },
	})
	ch := "0193f0f0-0000-7000-8000-0000000000e1"
	e.channels.allow(ch, alice, bob, admin)
	return e
}

func TestUploadLimits(t *testing.T) {
	e := attachmentEnv(t)
	ctx := context.Background()
	if _, err := e.uc.RequestUpload(ctx, asAlice, usecase.UploadInput{FileName: "a.txt", Size: 52428801, MimeType: "text/plain"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("size err = %v", err)
	}
	if _, err := e.uc.RequestUpload(ctx, asAlice, usecase.UploadInput{FileName: " ", Size: 1, MimeType: "text/plain"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("name err = %v", err)
	}
	up, err := e.uc.RequestUpload(ctx, asAlice, usecase.UploadInput{FileName: "../a.txt", Size: 10, MimeType: "text/plain; charset=utf-8"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := e.repo.Attachment(ctx, ws, up.AttachmentID)
	if err != nil || a.FileName != "a.txt" || a.MimeType != "text/plain" || a.TaskID != "" {
		t.Fatalf("stored = %+v, %v", a, err)
	}
}

func TestAttachOnlyOwnUnusedFilesAndAtMostTen(t *testing.T) {
	e := attachmentEnv(t)
	ctx := context.Background()
	ch := "0193f0f0-0000-7000-8000-0000000000e1"
	task := e.create(asAlice, usecase.CreateInput{ChannelID: ch, Title: "one"})
	own, err := e.uc.RequestUpload(ctx, asAlice, usecase.UploadInput{FileName: "a.txt", Size: 10, MimeType: "text/plain"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := e.uc.RequestUpload(ctx, asBob, usecase.UploadInput{FileName: "b.txt", Size: 10, MimeType: "text/plain"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.uc.AttachmentURL(ctx, asBob, own.AttachmentID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other user's unused file err = %v", err)
	}
	if _, err := e.uc.Update(ctx, asAlice, task.ID, domain.Patch{}, []string{other.AttachmentID}); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("bob's file err = %v", err)
	}
	ids := make([]string, 11)
	for i := range ids {
		ids[i] = fmt.Sprintf("0193f0f0-0000-7000-8000-%012d", i)
	}
	if _, err := e.uc.Update(ctx, asAlice, task.ID, domain.Patch{}, ids); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("too many err = %v", err)
	}
	got, err := e.uc.Update(ctx, asAlice, task.ID, domain.Patch{}, []string{own.AttachmentID})
	if err != nil {
		t.Fatal(err)
	}
	files, err := e.uc.AttachmentsOf(ctx, got.ID)
	if err != nil || len(files) != 1 || files[0].ID != own.AttachmentID {
		t.Fatalf("files = %+v, %v", files, err)
	}
	if _, err := e.uc.AttachmentURL(ctx, asAlice, own.AttachmentID); err != nil {
		t.Fatalf("owner download: %v", err)
	}
	// Removing the file from the task makes it unused again, not deleted.
	if _, err := e.uc.Update(ctx, asAlice, task.ID, domain.Patch{}, []string{}); err != nil {
		t.Fatal(err)
	}
	a, err := e.repo.Attachment(ctx, ws, own.AttachmentID)
	if err != nil || a.TaskID != "" {
		t.Fatalf("after detach = %+v, %v", a, err)
	}
}

func TestAttachmentURLFollowsTaskVisibility(t *testing.T) {
	e := attachmentEnv(t)
	ctx := context.Background()
	ch := "0193f0f0-0000-7000-8000-0000000000e1"
	task := e.create(asAlice, usecase.CreateInput{ChannelID: ch, Title: "one"})
	up, err := e.uc.RequestUpload(ctx, asAlice, usecase.UploadInput{FileName: "a.txt", Size: 10, MimeType: "text/plain"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.uc.Update(ctx, asAlice, task.ID, domain.Patch{}, []string{up.AttachmentID}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.uc.AttachmentURL(ctx, asBob, up.AttachmentID); err != nil {
		t.Fatalf("bob reads the channel: %v", err)
	}
	if _, err := e.uc.AttachmentURL(ctx, asCarol, up.AttachmentID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("carol cannot read: %v", err)
	}
}
