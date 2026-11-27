// Package usecase holds the project board flows and the ports they need.
package usecase

import (
	"context"
	"time"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/domain"
)

// Repository is the storage the use cases need. Every method scopes to the
// workspace, which callers read from the Principal. A missing row is an error
// wrapping app.ErrNotFound.
type Repository interface {
	InsertProject(ctx context.Context, p domain.Project) (domain.Project, error)
	GetProject(ctx context.Context, workspaceID, id string) (domain.Project, error)
	ListProjects(ctx context.Context, workspaceID string, status domain.Status, archived string) ([]domain.Project, error)
	UpdateProject(ctx context.Context, p domain.Project) (domain.Project, error)
	ArchiveProject(ctx context.Context, workspaceID, id string, now time.Time) error
	RestoreProject(ctx context.Context, workspaceID, id string, now time.Time) error

	InsertColumn(ctx context.Context, c domain.Column) (domain.Column, error)
	GetColumn(ctx context.Context, projectID, id string) (domain.Column, error)
	ListColumns(ctx context.Context, projectID string) ([]domain.Column, error)
	UpdateColumn(ctx context.Context, c domain.Column) (domain.Column, error)
	DeleteColumn(ctx context.Context, projectID, id string) error
	ReorderColumns(ctx context.Context, projectID string, ids []string) error
	CountColumns(ctx context.Context, projectID string) (int, error)
	// FirstColumnForStatus returns the first column, by position, bound to a status.
	FirstColumnForStatus(ctx context.Context, projectID, statusKey string) (domain.Column, error)
}

// Permissions answers workspace role questions. A missing provider answers
// false, so the safest reading wins.
type Permissions interface {
	// Role returns the caller's role in the workspace, or an error wrapping
	// app.ErrNotFound when the user is not a member.
	Role(ctx context.Context, workspaceID, userID string) (app.Role, error)
}

// Cards moves the cards of a deleted column. It is provided by the task
// module; nil means cards cannot be moved, so a column with cards cannot be
// deleted.
type Cards interface {
	MoveCards(ctx context.Context, workspaceID, projectID, fromColumnID, toColumnID, actorID string) error
}
