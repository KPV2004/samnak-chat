package usecase

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/domain"
)

// Get returns one task the caller can read (TASK-05). A task in a channel the
// caller cannot read is app.ErrNotFound, like a missing one.
func (s *Service) Get(ctx context.Context, p app.Principal, id string) (domain.Task, error) {
	t, err := s.d.Repo.Get(ctx, p.WorkspaceID, id)
	return s.readable(ctx, p, t, err)
}

// ListQuery selects a page of tasks, newest first. Empty fields do not filter.
type ListQuery struct {
	ProjectID string
	ColumnID  string
	Assignee  string   // "me" or "any"; both are allowed, only "me" filters
	Creator   string   // "me"
	Statuses  []string // todo, doing, done
	ChannelID string
	// Due is "overdue" (past due and not done), "today" or "week" (this UTC
	// day, or the next seven days from the start of it).
	Due    string
	Cursor string // the ID of the last task of the previous page
	Limit  int
}

// Page is one page of tasks. NextCursor is empty on the last page.
type Page struct {
	Items      []domain.Task
	NextCursor string
}

// The list looks at the database in batches and keeps what the caller can
// read, so a person who sees few channels is not shown an empty page while
// more of their tasks wait further back.
const (
	scanMin    = 50
	scanRounds = 20
)

// List returns the tasks the caller can read: those whose channel passes
// ChannelAccess (TASK-04, TASK-05).
func (s *Service) List(ctx context.Context, p app.Principal, q ListQuery) (Page, error) {
	flt, err := s.filter(p, q)
	if err != nil {
		return Page{}, err
	}
	board := q.ProjectID != "" || q.ColumnID != ""
	cursor, err := decodeCursor(q.Cursor, board, q.ProjectID, q.ColumnID)
	if err != nil {
		return Page{}, err
	}
	flt.AfterPosition = coalesceCursor(cursor)
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)

	readable := map[string]bool{}
	can := func(channelID string) (bool, error) {
		if ok, seen := readable[channelID]; seen {
			return ok, nil
		}
		ok, err := s.canRead(ctx, p.WorkspaceID, channelID, p.UserID)
		if err == nil {
			readable[channelID] = ok
		}
		return ok, err
	}
	if flt.ChannelID != "" {
		if ok, err := can(flt.ChannelID); err != nil || !ok {
			return Page{}, err
		}
	}

	batch := max(limit+1, scanMin)
	after := cursor.ID
	var items []domain.Task
	for range scanRounds {
		rows, err := s.d.Repo.List(ctx, p.WorkspaceID, flt, after, batch)
		if err != nil {
			return Page{}, err
		}
		for _, t := range rows {
			ok, err := can(t.ChannelID)
			if err != nil {
				return Page{}, err
			}
			if ok {
				items = append(items, t)
			}
		}
		if len(items) > limit {
			items = items[:limit+1]
			break
		}
		if len(rows) < batch {
			return Page{Items: items}, nil
		}
		// Advance past the last row the database returned, readable or not.
		last := rows[len(rows)-1]
		after = last.ID
		if board {
			flt.AfterPosition = coalesced(last.ProjectPosition)
		}
	}
	if len(items) > limit {
		items = items[:limit]
		return Page{Items: items, NextCursor: encodeCursor(items[limit-1], board, q.ProjectID, q.ColumnID)}, nil
	}
	// The scan gave up before reaching the end; continue where it stopped.
	if board {
		if len(items) > 0 {
			return Page{Items: items, NextCursor: encodeCursor(items[len(items)-1], board, q.ProjectID, q.ColumnID)}, nil
		}
		return Page{Items: items, NextCursor: encodeCursorPosition(flt.AfterPosition, after, q.ProjectID, q.ColumnID)}, nil
	}
	return Page{Items: items, NextCursor: after}, nil
}

// coalesceCursor returns the cursor position, treating the zero value as no
// cursor at all.
func coalesceCursor(c boardCursor) *int {
	if c.ID == "" {
		return nil
	}
	return &c.Position
}

// boardCursor is the opaque cursor of a board page.
type boardCursor struct {
	Position  int    `json:"p"`
	ID        string `json:"i"`
	ProjectID string `json:"pr"`
	ColumnID  string `json:"c"`
}

// noPosition is the COALESCE value of a card without a position: nulls sort
// after every real position.
const noPosition = 2147483647

func coalesced(p *int) *int {
	if p == nil {
		v := noPosition
		return &v
	}
	return p
}

func encodeCursor(t domain.Task, board bool, projectID, columnID string) string {
	if !board {
		return t.ID
	}
	return encodeCursorPosition(coalesced(t.ProjectPosition), t.ID, projectID, columnID)
}

func encodeCursorPosition(position *int, id, projectID, columnID string) string {
	c := boardCursor{Position: noPosition, ID: id, ProjectID: projectID, ColumnID: columnID}
	if position != nil {
		c.Position = *position
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeCursor(raw string, board bool, projectID, columnID string) (boardCursor, error) {
	if raw == "" {
		return boardCursor{}, nil
	}
	if !board {
		if !validID(raw) {
			return boardCursor{}, invalid("cursor is not valid")
		}
		return boardCursor{ID: raw}, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return boardCursor{}, invalid("cursor is not valid")
	}
	var c boardCursor
	if err := json.Unmarshal(decoded, &c); err != nil || !validID(c.ID) {
		return boardCursor{}, invalid("cursor is not valid")
	}
	if c.ProjectID != projectID || c.ColumnID != columnID {
		return boardCursor{}, invalid("cursor belongs to another board or column")
	}
	return c, nil
}

func (s *Service) filter(p app.Principal, q ListQuery) (Filter, error) {
	f := Filter{ChannelID: q.ChannelID, ProjectID: q.ProjectID, ColumnID: q.ColumnID}
	switch q.Assignee {
	case "", "any":
	case "me":
		f.AssigneeID = p.UserID
	default:
		return Filter{}, invalid("assignee must be me or any")
	}
	switch q.Creator {
	case "":
	case "me":
		f.CreatorID = p.UserID
	default:
		return Filter{}, invalid("creator must be me")
	}
	for _, name := range q.Statuses {
		st := domain.Status(name)
		if !st.Valid() {
			return Filter{}, invalid("status must be todo, doing or done")
		}
		f.Statuses = append(f.Statuses, st)
	}
	if q.ChannelID != "" && !validID(q.ChannelID) {
		return Filter{}, invalid("channel_id is not a valid ID")
	}
	now := s.clock()
	day := now.Truncate(24 * time.Hour)
	switch q.Due {
	case "":
	case "overdue":
		f.DueBefore, f.OpenOnly = &now, true
	case "today":
		end := day.Add(24 * time.Hour)
		f.DueFrom, f.DueBefore = &day, &end
	case "week":
		end := day.Add(7 * 24 * time.Hour)
		f.DueFrom, f.DueBefore = &day, &end
	default:
		return Filter{}, invalid("due must be overdue, today or week")
	}
	return f, nil
}

// ProjectIDsForUser returns the boards the user created or is assigned work
// on, for the project module's guest visibility rule.
func (s *Service) ProjectIDsForUser(ctx context.Context, workspaceID, userID string) ([]string, error) {
	return s.d.Repo.ListProjectIDsForUser(ctx, workspaceID, userID)
}

// CountProjectTasks counts the cards of each board that the user may read.
// Channels that cannot be read are left out, so a board never shows a count
// larger than the cards the user can open.
func (s *Service) CountProjectTasks(ctx context.Context, workspaceID, userID string, projectIDs []string) (map[string]int, error) {
	out := map[string]int{}
	if len(projectIDs) == 0 {
		return out, nil
	}
	refs, err := s.d.Repo.ListProjectCardRefs(ctx, workspaceID, projectIDs)
	if err != nil {
		return nil, err
	}
	readable := map[string]bool{}
	for _, ref := range refs {
		ok, seen := readable[ref.ChannelID]
		if !seen {
			ok, err = s.canRead(ctx, workspaceID, ref.ChannelID, userID)
			if err != nil {
				return nil, err
			}
			readable[ref.ChannelID] = ok
		}
		if ok {
			out[ref.ProjectID]++
		}
	}
	return out, nil
}
