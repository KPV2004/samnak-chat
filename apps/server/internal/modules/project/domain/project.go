// Package domain holds the project model and the rules that hold regardless
// of storage (SRS P-1..P-11).
package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
)

// Status is a project's state.
type Status string

const (
	StatusActive     Status = "active"
	StatusInProgress Status = "in_progress"
	StatusCompleted  Status = "completed"
)

// Limits of the text fields, counted in characters.
const (
	MaxNameRunes        = 100
	MaxDescriptionRunes = 4000
	MaxColumnNameRunes  = 60
)

// DefaultColumn binds a name to a task status.
type DefaultColumn struct {
	Name      string
	StatusKey string
}

// DefaultColumns are the columns a new project starts with, each bound to the
// matching task status.
var DefaultColumns = []DefaultColumn{
	{"To do", "todo"}, {"In progress", "doing"}, {"Done", "done"},
}

func (s Status) Valid() bool {
	return s == StatusActive || s == StatusInProgress || s == StatusCompleted
}

// Project is one board. An empty ArchivedAt means it is live.
type Project struct {
	ID          string
	WorkspaceID string
	Name        string
	Description string
	Status      Status
	DueAt       *time.Time
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ArchivedAt  *time.Time
	// TaskCount is filled by the use case from the task module; it is zero
	// unless the caller asked for counts.
	TaskCount int
	// TicketCount is filled by the use case from the helpdesk module.
	TicketCount int
}

// Column is one column of a board. Position is 0-based and contiguous.
type Column struct {
	ID        string
	ProjectID string
	Name      string
	Position  int
	// StatusKey optionally binds the column to a task status (todo/doing/done).
	StatusKey string
	CreatedAt time.Time
}

// NewProjectInput is what a caller chooses when creating a project.
type NewProjectInput struct {
	WorkspaceID string
	CreatedBy   string
	Name        string
	Description string
	Status      Status
	DueAt       *time.Time
}

// NewProject validates and builds a project. A zero Status means active.
func NewProject(in NewProjectInput, id string, now time.Time) (Project, error) {
	name, err := nameField(in.Name, "name", MaxNameRunes)
	if err != nil {
		return Project{}, err
	}
	desc, err := descField(in.Description)
	if err != nil {
		return Project{}, err
	}
	status := in.Status
	if status == "" {
		status = StatusActive
	}
	if !status.Valid() {
		return Project{}, fmt.Errorf("status %q: %w", status, app.ErrInvalid)
	}
	return Project{
		ID: id, WorkspaceID: in.WorkspaceID, Name: name, Description: desc, Status: status,
		DueAt: in.DueAt, CreatedBy: in.CreatedBy, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// NewColumnInput is what a caller chooses when adding a column.
type NewColumnInput struct {
	ProjectID string
	Name      string
	Position  int
	StatusKey string
}

// NewColumn validates and builds a column.
func NewColumn(in NewColumnInput, id string, now time.Time) (Column, error) {
	name, err := nameField(in.Name, "column name", MaxColumnNameRunes)
	if err != nil {
		return Column{}, err
	}
	key := strings.TrimSpace(in.StatusKey)
	if key != "" && !validStatusKey(key) {
		return Column{}, fmt.Errorf("status_key %q: %w", key, app.ErrInvalid)
	}
	return Column{ID: id, ProjectID: in.ProjectID, Name: name, Position: in.Position, StatusKey: key, CreatedAt: now}, nil
}

func validStatusKey(s string) bool {
	switch s {
	case "todo", "doing", "done":
		return true
	}
	return false
}

// Rename validates a new project name and returns it trimmed.
func Rename(s string) (string, error) { return nameField(s, "name", MaxNameRunes) }

// RenameColumn validates a new column name.
func RenameColumn(s string) (string, error) { return nameField(s, "column name", MaxColumnNameRunes) }

// Describe validates a description and returns it trimmed.
func Describe(s string) (string, error) { return descField(s) }

func nameField(s, label string, max int) (string, error) {
	v := strings.TrimSpace(s)
	if v == "" || utf8.RuneCountInString(v) > max {
		return "", fmt.Errorf("%s must be 1..%d characters: %w", label, max, app.ErrInvalid)
	}
	return v, nil
}

func descField(s string) (string, error) {
	v := strings.TrimSpace(s)
	if utf8.RuneCountInString(v) > MaxDescriptionRunes {
		return "", fmt.Errorf("description must be at most %d characters: %w", MaxDescriptionRunes, app.ErrInvalid)
	}
	return v, nil
}
