-- +goose Up
CREATE TABLE project_columns (
    id          uuid PRIMARY KEY,
    project_id  uuid NOT NULL,
    name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    position    integer NOT NULL,
    status_key  text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, position)
);
CREATE INDEX project_columns_project_idx ON project_columns (project_id, position);

-- +goose Down
DROP TABLE project_columns;
