-- +goose Up
CREATE TABLE project_projects (
    id            uuid PRIMARY KEY,
    workspace_id  uuid NOT NULL,
    name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    description   text NOT NULL DEFAULT '' CHECK (char_length(description) <= 4000),
    status        text NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active', 'in_progress', 'completed')),
    due_at        timestamptz,
    created_by    uuid NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    archived_at   timestamptz
);
CREATE INDEX project_projects_workspace_idx ON project_projects (workspace_id, status, created_at DESC);
CREATE INDEX project_projects_creator_idx ON project_projects (workspace_id, created_by);

-- +goose Down
DROP TABLE project_projects;
