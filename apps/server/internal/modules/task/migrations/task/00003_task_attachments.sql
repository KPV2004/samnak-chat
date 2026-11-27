-- +goose Up
CREATE TABLE task_attachments (
    id           uuid PRIMARY KEY,
    task_id      uuid REFERENCES task_items (id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL,
    uploader_id  uuid NOT NULL,
    object_key   text NOT NULL,
    file_name    text NOT NULL CHECK (char_length(file_name) BETWEEN 1 AND 255),
    size         bigint NOT NULL CHECK (size BETWEEN 1 AND 52428800),
    mime_type    text NOT NULL CHECK (char_length(mime_type) BETWEEN 1 AND 127),
    created_at   timestamptz NOT NULL
);
CREATE INDEX task_attachments_task_idx ON task_attachments (task_id, created_at, id) WHERE task_id IS NOT NULL;
CREATE INDEX task_attachments_unused_idx ON task_attachments (workspace_id, uploader_id, created_at, id) WHERE task_id IS NULL;

-- +goose Down
DROP INDEX task_attachments_unused_idx;
DROP INDEX task_attachments_task_idx;
DROP TABLE task_attachments;
