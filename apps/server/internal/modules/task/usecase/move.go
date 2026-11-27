package usecase

import (
	"context"
	"fmt"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/domain"
)

// MoveCard moves one card to columnID at position (0-based, clamped to the
// end). It checks that the caller may edit the task and that the board and
// column exist in the workspace; a missing one is reported as not found.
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
		if err := s.checkBoard(ctx, p.WorkspaceID, t, domain.Patch{ColumnSet: true, ColumnID: columnID}); err != nil {
			return err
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
			if err := s.d.Repo.UpdateCard(ctx, p.WorkspaceID, c.ID, columnID, &pos, now); err != nil {
				return err
			}
		}
		t.ProjectColumnID = columnID
		t.ProjectPosition = &at
		t.UpdatedAt = now
		stored = t
		return nil
	})
	if err != nil {
		return domain.Task{}, err
	}
	return stored, nil
}

// MoveCards moves every card of fromColumnID to the end of toColumnID. The
// project module calls it when a column is deleted.
func (s *Service) MoveCards(ctx context.Context, workspaceID, projectID, fromColumnID, toColumnID string) error {
	return s.d.Tx.Do(ctx, func(ctx context.Context) error {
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
			if err := s.d.Repo.UpdateCard(ctx, workspaceID, c.ID, toColumnID, &pos, now); err != nil {
				return err
			}
			pos++
		}
		return nil
	})
}
