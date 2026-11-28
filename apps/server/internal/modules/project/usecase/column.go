package usecase

import (
	"context"
	"fmt"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/project/domain"
)

// AddColumn appends a free-name column to a board. The caller must be able to
// manage the board.
func (s *Service) AddColumn(ctx context.Context, p app.Principal, projectID, name, statusKey string) (domain.Column, error) {
	proj, err := s.managedProject(ctx, p, projectID)
	if err != nil {
		return domain.Column{}, err
	}
	cols, err := s.d.Repo.ListColumns(ctx, proj.ID)
	if err != nil {
		return domain.Column{}, err
	}
	c, err := domain.NewColumn(domain.NewColumnInput{ProjectID: proj.ID, Name: name, Position: len(cols), StatusKey: statusKey}, newID(), s.clock())
	if err != nil {
		return domain.Column{}, err
	}
	return s.d.Repo.InsertColumn(ctx, c)
}

// RenameColumn renames one column. The caller must be able to manage the
// board.
func (s *Service) RenameColumn(ctx context.Context, p app.Principal, projectID, columnID, name string, statusKey *string) (domain.Column, error) {
	proj, err := s.managedProject(ctx, p, projectID)
	if err != nil {
		return domain.Column{}, err
	}
	col, err := s.d.Repo.GetColumn(ctx, proj.ID, columnID)
	if err != nil {
		return domain.Column{}, err
	}
	if name != "" {
		clean, err := domain.RenameColumn(name)
		if err != nil {
			return domain.Column{}, err
		}
		col.Name = clean
	}
	if statusKey != nil {
		col.StatusKey = *statusKey
	}
	return s.d.Repo.UpdateColumn(ctx, col)
}

// ReorderColumns sets the order of a board's columns. ids must list every
// column of the board exactly once.
func (s *Service) ReorderColumns(ctx context.Context, p app.Principal, projectID string, ids []string) ([]domain.Column, error) {
	proj, err := s.managedProject(ctx, p, projectID)
	if err != nil {
		return nil, err
	}
	cols, err := s.d.Repo.ListColumns(ctx, proj.ID)
	if err != nil {
		return nil, err
	}
	if len(ids) != len(cols) {
		return nil, invalid("order must list every column")
	}
	have := make(map[string]bool, len(cols))
	for _, c := range cols {
		have[c.ID] = true
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !have[id] || seen[id] {
			return nil, invalid("order must list every column exactly once")
		}
		seen[id] = true
	}
	if err := s.d.Repo.ReorderColumns(ctx, proj.ID, ids); err != nil {
		return nil, err
	}
	return s.d.Repo.ListColumns(ctx, proj.ID)
}

// DeleteColumn removes a column. When it is the board's last column it is
// refused. Cards in it move to TargetColumnID; an empty target means the
// first remaining column (SRS P-6, decisions.md F1).
func (s *Service) DeleteColumn(ctx context.Context, p app.Principal, projectID, columnID, targetColumnID string) ([]domain.Column, error) {
	proj, err := s.managedProject(ctx, p, projectID)
	if err != nil {
		return nil, err
	}
	cols, err := s.d.Repo.ListColumns(ctx, proj.ID)
	if err != nil {
		return nil, err
	}
	if len(cols) <= 1 {
		return nil, fmt.Errorf("cannot delete the last column: %w", app.ErrConflict)
	}
	found := false
	for _, c := range cols {
		if c.ID == columnID {
			found = true
			break
		}
	}
	if !found {
		return nil, notFound("column", columnID)
	}
	target := targetColumnID
	if target == "" {
		for _, c := range cols {
			if c.ID != columnID {
				target = c.ID
				break
			}
		}
	} else {
		ok := false
		for _, c := range cols {
			if c.ID == target && c.ID != columnID {
				ok = true
				break
			}
		}
		if !ok {
			return nil, invalid("target column is not on this board")
		}
	}
	if s.d.Cards != nil {
		if err := s.d.Cards.MoveCards(ctx, p.WorkspaceID, proj.ID, columnID, target, p.UserID); err != nil {
			return nil, err
		}
	}
	var out []domain.Column
	err = s.d.Tx.Do(ctx, func(ctx context.Context) error {
		if err := s.d.Repo.DeleteColumn(ctx, proj.ID, columnID); err != nil {
			return err
		}
		rest, err := s.d.Repo.ListColumns(ctx, proj.ID)
		if err != nil {
			return err
		}
		ids := make([]string, len(rest))
		for i, c := range rest {
			ids[i] = c.ID
		}
		if err := s.d.Repo.ReorderColumns(ctx, proj.ID, ids); err != nil {
			return err
		}
		out, err = s.d.Repo.ListColumns(ctx, proj.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// managedProject is managed() with the ID check.
func (s *Service) managedProject(ctx context.Context, p app.Principal, id string) (domain.Project, error) {
	if !validID(id) {
		return domain.Project{}, notFound("project", id)
	}
	return s.managed(ctx, p, id)
}
