package usecase

import (
	"context"
	"fmt"

	"github.com/KPV2004/samnak-chat/apps/server/internal/app"
	"github.com/KPV2004/samnak-chat/apps/server/internal/modules/task/domain"
)

// Update edits a task the caller can read and may edit: its creator, its
// assignee, the owner or an admin (TASK-05). It publishes task.assigned,
// task.status_changed and task.updated for what changed, in the same
// transaction as the write (TASK-08). An edit that changes nothing writes and
// publishes nothing.
func (s *Service) Update(ctx context.Context, p app.Principal, id string, patch domain.Patch, attachmentIDs ...[]string) (domain.Task, error) {
	if patch.AssigneeSet && patch.AssigneeID != "" && !validID(patch.AssigneeID) {
		return domain.Task{}, invalid("assignee_id is not a valid ID")
	}
	var stored domain.Task
	err := s.d.Tx.Do(ctx, func(ctx context.Context) error {
		t, err := s.d.Repo.GetForUpdate(ctx, p.WorkspaceID, id)
		if t, err = s.readable(ctx, p, t, err); err != nil {
			return err
		}
		if !t.CanEdit(p) {
			return fmt.Errorf("only the creator, the assignee or an admin can edit this task: %w", app.ErrForbidden)
		}
		if err := s.checkBoard(ctx, p.WorkspaceID, t, patch); err != nil {
			return err
		}
		// A bound target column decides the status: an explicit status that
		// disagrees is a contract error, and status omitted follows the key.
		// The board may be set in the same patch (link from a task sheet), so
		// validate against the patch's project, not the stored one.
		effectiveProject := t.ProjectID
		if patch.ProjectSet {
			effectiveProject = patch.ProjectID
		}
		if patch.ColumnSet && patch.ColumnID != "" {
			col, err := s.columnInfo(ctx, p.WorkspaceID, effectiveProject, patch.ColumnID)
			if err != nil {
				return err
			}
			if col.StatusKey != "" {
				if patch.Status != nil && string(*patch.Status) != col.StatusKey {
					return invalid("status %q does not match the column's status %q", *patch.Status, col.StatusKey)
				}
				if patch.Status == nil {
					st := domain.Status(col.StatusKey)
					patch.Status = &st
				}
			}
		}
		// A status change on an archived board is refused: the project
		// lookup answers not found for an archived board.
		if t.ProjectID != "" && !patch.ColumnSet && patch.Status != nil && *patch.Status != t.Status {
			if s.d.Boards == nil {
				return fmt.Errorf("projects are not available: %w", app.ErrInvalid)
			}
			if err := s.d.Boards.Project(ctx, p.WorkspaceID, t.ProjectID); err != nil {
				return err
			}
		}
		// A card that moves to a column without a position goes to the end.
		if patch.ColumnSet && !patch.PositionSet && patch.ColumnID != "" && patch.ColumnID != t.ProjectColumnID {
			if err := s.d.Repo.LockCardColumn(ctx, patch.ColumnID); err != nil {
				return err
			}
			pos, err := s.d.Repo.NextCardPosition(ctx, patch.ColumnID)
			if err != nil {
				return err
			}
			patch.PositionSet, patch.Position = true, &pos
		}
		// A new assignee must be a member who can read the channel; an
		// assignee nobody changed is left alone even if they have left since.
		if patch.AssigneeSet && patch.AssigneeID != "" && patch.AssigneeID != t.AssigneeID {
			if err := s.checkAssignee(ctx, p.WorkspaceID, t.ChannelID, patch.AssigneeID); err != nil {
				return err
			}
		}
		out, err := t.Apply(patch, s.clock())
		if err != nil {
			return err
		}
		// A status changed from elsewhere moves the card to the first column
		// bound to it, at the end. Without one the card stays in its column.
		if out.StatusChanged && !patch.ColumnSet && t.ProjectID != "" && t.ProjectColumnID != "" && s.d.Boards != nil {
			col, found, err := s.d.Boards.FirstColumnForStatus(ctx, p.WorkspaceID, t.ProjectID, string(t.Status))
			if err != nil {
				return err
			}
			if found && col.ID != t.ProjectColumnID {
				if err := s.d.Repo.LockCardColumn(ctx, col.ID); err != nil {
					return err
				}
				pos, err := s.d.Repo.NextCardPosition(ctx, col.ID)
				if err != nil {
					return err
				}
				t.ProjectColumnID = col.ID
				t.ProjectPosition = &pos
				out.Updated = true
			}
		}
		// Attachment edits are independent of patch.Any(): a request may set
		// only attachment_ids.
		var setIDs []string
		hasAttachments := len(attachmentIDs) > 0 && attachmentIDs[0] != nil
		if hasAttachments {
			setIDs = attachmentIDs[0]
			if _, err := s.checkAttachments(ctx, p, t, setIDs); err != nil {
				return err
			}
		}
		if !out.Any() && !hasAttachments {
			stored = t
			return nil
		}
		if out.Any() {
			if stored, err = s.d.Repo.Update(ctx, t); err != nil {
				return err
			}
		} else {
			stored = t
		}
		if hasAttachments {
			if err := s.d.Repo.ReplaceTaskAttachments(ctx, p.WorkspaceID, t.ID, setIDs); err != nil {
				return err
			}
		}
		if !out.Any() {
			return nil
		}
		return s.publishEdit(ctx, p, stored, out)
	})
	if err != nil {
		return domain.Task{}, err
	}
	return stored, nil
}

func (s *Service) publishEdit(ctx context.Context, p app.Principal, t domain.Task, out domain.Outcome) error {
	if out.Assigned {
		if err := s.publish(func(ev Events) error { return ev.Assigned(ctx, t, p.UserID) }); err != nil {
			return err
		}
	}
	if out.StatusChanged {
		if err := s.publish(func(ev Events) error { return ev.StatusChanged(ctx, t, out.From, p.UserID) }); err != nil {
			return err
		}
	}
	if out.Updated {
		return s.publish(func(ev Events) error { return ev.Updated(ctx, t) })
	}
	return nil
}

// checkBoard validates a board move against the project module. A project or
// column that is not in the workspace is reported as not found, so a hidden
// board looks like a missing one (P-6). Without the project module any board
// reference is refused.
func (s *Service) checkBoard(ctx context.Context, workspaceID string, t domain.Task, patch domain.Patch) error {
	// Clearing the board also clears the column and position in Apply, so a
	// stale column must not be checked against an empty project.
	if patch.ProjectSet && patch.ProjectID == "" {
		return nil
	}
	projectID := t.ProjectID
	if patch.ProjectSet {
		projectID = patch.ProjectID
	}
	columnID := t.ProjectColumnID
	if patch.ColumnSet {
		columnID = patch.ColumnID
	}
	if projectID == "" && columnID == "" {
		return nil
	}
	if s.d.Boards == nil {
		return fmt.Errorf("projects are not available: %w", app.ErrInvalid)
	}
	if projectID == "" {
		return fmt.Errorf("a column needs a project: %w", app.ErrInvalid)
	}
	if err := s.d.Boards.Project(ctx, workspaceID, projectID); err != nil {
		return err
	}
	if columnID == "" {
		return nil
	}
	_, err := s.d.Boards.Column(ctx, workspaceID, projectID, columnID)
	return err
}
