-- +goose Up
ALTER TABLE task_items
  ADD COLUMN project_id uuid,
  ADD COLUMN project_column_id uuid,
  ADD COLUMN project_position integer;
CREATE INDEX task_items_project_idx ON task_items (workspace_id, project_id, project_column_id, project_position);

-- +goose Down
DROP INDEX IF EXISTS task_items_project_idx;
ALTER TABLE task_items
  DROP COLUMN IF EXISTS project_position,
  DROP COLUMN IF EXISTS project_column_id,
  DROP COLUMN IF EXISTS project_id;
