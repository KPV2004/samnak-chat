-- +goose Up
CREATE INDEX project_projects_archived_idx ON project_projects (workspace_id, archived_at, created_at DESC);

-- +goose Down
DROP INDEX project_projects_archived_idx;
