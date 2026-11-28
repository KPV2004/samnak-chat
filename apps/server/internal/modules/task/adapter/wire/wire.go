// Package wire holds the JSON shapes of the task module's REST responses.
package wire

import (
	"time"

	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/domain"
)

// Task is one task as a reader of its channel sees it.
type Task struct {
	ID              string     `json:"id"`
	ChannelID       string     `json:"channel_id"`
	MessageID       *string    `json:"message_id" doc:"The task card's message; null until the card is posted"`
	SourceMessageID *string    `json:"source_message_id" doc:"The message the task was created from, if any"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	CreatorID       string     `json:"creator_id"`
	AssigneeID      *string    `json:"assignee_id"`
	DueAt           *time.Time `json:"due_at"`
	Priority        string     `json:"priority" enum:"low,normal,high"`
	Status          string     `json:"status" enum:"todo,doing,done"`
	ProjectID       *string    `json:"project_id" doc:"The board the card belongs to; null when not on a board"`
	ProjectColumnID *string    `json:"project_column_id" doc:"The column the card sits in"`
	ProjectPosition *int       `json:"project_position" doc:"0-based place in the column"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	Attachments     []TaskFile `json:"attachments,omitempty" doc:"Files of the task; present on a task, not in a list"`
}

// TaskFile is one file of a task.
type TaskFile struct {
	ID       string `json:"id"`
	FileName string `json:"file_name"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type"`
}

// ToAttachments converts a task's files.
func ToAttachments(as []domain.Attachment) []TaskFile {
	out := make([]TaskFile, len(as))
	for i, a := range as {
		out[i] = TaskFile{ID: a.ID, FileName: a.FileName, Size: a.Size, MimeType: a.MimeType}
	}
	return out
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ToTask converts a task.
func ToTask(t domain.Task) Task {
	var due *time.Time
	if t.DueAt != nil {
		d := t.DueAt.UTC()
		due = &d
	}
	return Task{
		ID: t.ID, ChannelID: t.ChannelID, MessageID: optional(t.MessageID), SourceMessageID: optional(t.SourceMessageID),
		Title: t.Title, Description: t.Description, CreatorID: t.CreatorID, AssigneeID: optional(t.AssigneeID), DueAt: due,
		Priority: string(t.Priority), Status: string(t.Status), CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC(),
		ProjectID: optional(t.ProjectID), ProjectColumnID: optional(t.ProjectColumnID), ProjectPosition: t.ProjectPosition,
	}
}

// ToTasks converts a page.
func ToTasks(ts []domain.Task) []Task {
	out := make([]Task, len(ts))
	for i, t := range ts {
		out[i] = ToTask(t)
	}
	return out
}
