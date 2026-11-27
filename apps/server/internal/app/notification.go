package app

import (
	"context"
	"maps"
	"slices"
	"sync"
)

// Notification is one notice for one user, produced by a source module's rule
// (NOTI-01). notify stores it before delivering it (NOTI-02).
type Notification struct {
	WorkspaceID string
	UserID      string
	Kind        string // "<module>.<name>", e.g. "chat.mention"
	Title       string
	Body        string
	Link        string // web path, e.g. "/chat/{channel_id}"
	// ChannelID is the chat channel the notice is about, if any. notify drops
	// notices for channels the user has muted (NOTI-07).
	ChannelID string
	Data      map[string]any
	// Key makes a notification idempotent: notify stores at most one
	// notification per (UserID, Key), so a redelivered event adds nothing.
	// Use the source object, e.g. "chat.message:{message_id}".
	Key string
}

// NotificationRule turns an event into the notifications it should produce.
type NotificationRule func(ctx context.Context, evt Event) ([]Notification, error)

// NotificationRegistry is what modules see as Deps.Notifications. They call On
// in Init and never call notify directly (NOTI-01).
type NotificationRegistry interface {
	On(eventName string, rule NotificationRule)
}

// NotificationRuleSource is the read side notify uses in Subscribe, after
// every module's Init has registered its rules.
type NotificationRuleSource interface {
	// Rules returns a copy of the registered rules by event name.
	Rules() map[string][]NotificationRule
}

// NotificationRules collects rules. The server passes one as
// Deps.Notifications whether or not notify is enabled; when notify is
// disabled nobody reads it, so the rules never run and the source module
// works as before (NOTI-05).
type NotificationRules struct {
	mu    sync.Mutex
	rules map[string][]NotificationRule
}

var (
	_ NotificationRegistry   = (*NotificationRules)(nil)
	_ NotificationRuleSource = (*NotificationRules)(nil)
)

func NewNotificationRules() *NotificationRules {
	return &NotificationRules{rules: map[string][]NotificationRule{}}
}

func (r *NotificationRules) On(eventName string, rule NotificationRule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rules[eventName] = append(r.rules[eventName], rule)
}

func (r *NotificationRules) Rules() map[string][]NotificationRule {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := maps.Clone(r.rules)
	for k, v := range out {
		out[k] = slices.Clone(v)
	}
	return out
}

// NoopNotificationRegistry drops every rule. Tests use it.
type NoopNotificationRegistry struct{}

func (NoopNotificationRegistry) On(string, NotificationRule) {}

// ProjectCards is what the project module uses to keep cards consistent when
// a column is deleted. The task module provides it.
type ProjectCards interface {
	MoveCards(ctx context.Context, workspaceID, projectID, fromColumnID, toColumnID, actorID string) error
}

// ProjectMembership answers which boards a user works on. The task module
// provides it so a guest sees only the boards that hold their own tasks.
type ProjectMembership interface {
	ProjectsForUser(ctx context.Context, workspaceID, userID string) ([]string, error)
}

// ProjectTaskCounter counts the cards of boards that a viewer may see. The
// task module provides it so the count never leaks work in unreadable
// channels.
type ProjectTaskCounter interface {
	CountProjectTasks(ctx context.Context, workspaceID, userID string, projectIDs []string) (map[string]int, error)
}

// ProjectTicketCounter counts the tickets of boards that a viewer may see. The
// helpdesk module provides it.
type ProjectTicketCounter interface {
	CountProjectTickets(ctx context.Context, workspaceID, userID string, admin bool, projectIDs []string) (map[string]int, error)
}

// ProjectTicketMembership answers which boards hold tickets a user may open.
// The helpdesk module provides it, so a guest sees boards with their tickets.
type ProjectTicketMembership interface {
	ProjectsWithUserTickets(ctx context.Context, workspaceID, userID string) ([]string, error)
}
