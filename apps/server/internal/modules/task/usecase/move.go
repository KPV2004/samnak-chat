package usecase

import (
	"context"
	"fmt"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/domain"
)

// columnInfo validates the task's board placement against the project module
// and returns the target column.
func (s *Service) columnInfo(ctx context.Context, workspaceID, projectID, columnID string) (BoardColumn, error) {
	if s.d.Boards == nil {
		return BoardColumn{}, fmt.Errorf("projects are not available: %w", app.ErrInvalid)
	}
	if projectID == "" {
		return BoardColumn{}, fmt.Errorf("a column needs a project: %w", app.ErrInvalid)
	}
	if err := s.d.Boards.Project(ctx, workspaceID, projectID); err != nil {
		return BoardColumn{}, err
	}
	return s.d.Boards.Column(ctx, workspaceID, projectID, columnID)
}

// MoveCard moves one card to columnID at position (0-based, clamped to the
// end). A column bound to a status also sets the card's status, in the same
// transaction and with the matching events.
func (s *Service) MoveCard(ctx context.Context, p app.Principal, taskID, columnID string, position int) (domain.Task, error) {
	var stored domain.Task
	err := s.d.Tx.Do(ctx, func(ctx context.Context) error {
		t, err := s.d.Repo.GetForUpdate(ctx, p.WorkspaceID, taskID)
		if t, err = s.readable(ctx, p, t, err); err != nil {
			return err
		}
		if !t.CanEdit(p) {
			return fmt.Errorf("only the creator, the assignee or an admin can move this card: %w", app.ErrForbidden)
		}
		col, err := s.columnInfo(ctx, p.WorkspaceID, t.ProjectID, columnID)
		if err != nil {
			return err
		}
		from := t.Status
		if col.StatusKey != "" {
			st := domain.Status(col.StatusKey)
			if !st.Valid() {
				return invalid("column status is not valid")
			}
			t.Status = st
		}
		cards, err := s.d.Repo.ListCardsInColumn(ctx, p.WorkspaceID, t.ProjectID, columnID)
		if err != nil {
			return err
		}
		order := make([]domain.Task, 0, len(cards)+1)
		for _, c := range cards {
			if c.ID != t.ID {
				order = append(order, c)
			}
		}
		at := position
		if at < 0 {
			at = 0
		}
		if at > len(order) {
			at = len(order)
		}
		order = append(order, domain.Task{})
		copy(order[at+1:], order[at:])
		order[at] = t
		now := s.clock()
		for i, c := range order {
			pos := i
			status := c.Status
			if c.ID == t.ID {
				status = t.Status
			}
			if err := s.d.Repo.UpdateCard(ctx, p.WorkspaceID, c.ID, columnID, &pos, status, now); err != nil {
				return err
			}
		}
		t.ProjectColumnID = columnID
		t.ProjectPosition = &at
		t.UpdatedAt = now
		stored = t
		if from != t.Status {
			if err := s.publish(func(ev Events) error { return ev.StatusChanged(ctx, t, from, p.UserID) }); err != nil {
				return err
			}
		}
		return s.publish(func(ev Events) error { return ev.Updated(ctx, t) })
	})
	if err != nil {
		return domain.Task{}, err
	}
	return stored, nil
}

// MoveCards moves every card of fromColumnID to the end of toColumnID and
// gives them the target column's bound status, with their events. The project
// module calls it when a column is deleted.
func (s *Service) MoveCards(ctx context.Context, workspaceID, projectID, fromColumnID, toColumnID, actorID string) error {
	return s.d.Tx.Do(ctx, func(ctx context.Context) error {
		col, err := s.columnInfo(ctx, workspaceID, projectID, toColumnID)
		if err != nil {
			return err
		}
		src, err := s.d.Repo.ListCardsInColumn(ctx, workspaceID, projectID, fromColumnID)
		if err != nil {
			return err
		}
		dst, err := s.d.Repo.ListCardsInColumn(ctx, workspaceID, projectID, toColumnID)
		if err != nil {
			return err
		}
		now := s.clock()
		pos := len(dst)
		for _, c := range src {
			from := c.Status
			if col.StatusKey != "" {
				c.Status = domain.Status(col.StatusKey)
			}
			if err := s.d.Repo.UpdateCard(ctx, workspaceID, c.ID, toColumnID, &pos, c.Status, now); err != nil {
				return err
			}
			at := pos
			pos++
			if from != c.Status {
				c.ProjectColumnID, c.ProjectPosition, c.UpdatedAt = toColumnID, &at, now
				if err := s.publish(func(ev Events) error { return ev.StatusChanged(ctx, c, from, actorID) }); err != nil {
					return err
				}
				if err := s.publish(func(ev Events) error { return ev.Updated(ctx, c) }); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
