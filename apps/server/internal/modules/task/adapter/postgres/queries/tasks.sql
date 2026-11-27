-- name: InsertTask :one
INSERT INTO task_items (id, workspace_id, channel_id, source_message_id, title, description, creator_id, assignee_id, due_at, priority, status, project_id, project_column_id, project_position, created_at, updated_at)
VALUES (@id, @workspace_id, @channel_id, @source_message_id, @title, @description, @creator_id, @assignee_id, @due_at, @priority, @status, @project_id, @project_column_id, @project_position, @created_at, @updated_at)
RETURNING *;

-- name: GetTask :one
SELECT * FROM task_items WHERE id = @id AND workspace_id = @workspace_id;

-- name: GetTaskForUpdate :one
SELECT * FROM task_items WHERE id = @id AND workspace_id = @workspace_id FOR UPDATE;

-- name: UpdateTask :one
UPDATE task_items
SET title = @title, description = @description, assignee_id = @assignee_id, due_at = @due_at,
    priority = @priority, status = @status, due_soon_sent_at = @due_soon_sent_at,
    overdue_sent_at = @overdue_sent_at, project_id = @project_id,
    project_column_id = @project_column_id, project_position = @project_position, updated_at = @updated_at
WHERE id = @id AND workspace_id = @workspace_id
RETURNING *;

-- name: SetTaskMessage :execrows
UPDATE task_items SET message_id = @message_id
WHERE id = @id AND workspace_id = @workspace_id AND message_id IS NULL;

-- name: ListTasks :many
SELECT * FROM task_items
WHERE workspace_id = @workspace_id
  AND (sqlc.narg('assignee_id')::uuid IS NULL OR assignee_id = sqlc.narg('assignee_id')::uuid)
  AND (sqlc.narg('creator_id')::uuid IS NULL OR creator_id = sqlc.narg('creator_id')::uuid)
  AND (sqlc.narg('channel_id')::uuid IS NULL OR channel_id = sqlc.narg('channel_id')::uuid)
  AND (sqlc.narg('project_id')::uuid IS NULL OR project_id = sqlc.narg('project_id')::uuid)
  AND (sqlc.narg('project_column_id')::uuid IS NULL OR project_column_id = sqlc.narg('project_column_id')::uuid)
  AND (cardinality(@statuses::text[]) = 0 OR status = ANY(@statuses::text[]))
  AND (sqlc.narg('due_from')::timestamptz IS NULL OR due_at >= sqlc.narg('due_from')::timestamptz)
  AND (sqlc.narg('due_before')::timestamptz IS NULL OR due_at < sqlc.narg('due_before')::timestamptz)
  AND (@open_only::boolean = false OR status <> 'done')
  AND (
    NOT @by_position::boolean
    OR sqlc.narg('after_id')::uuid IS NULL
    OR (COALESCE(project_position, 2147483647), id) > (COALESCE(sqlc.narg('after_position')::int, 2147483647), sqlc.narg('after_id')::uuid)
  )
  AND (@by_position::boolean OR sqlc.narg('after_id')::uuid IS NULL OR id < sqlc.narg('after_id')::uuid)
ORDER BY
  CASE WHEN @by_position::boolean THEN COALESCE(project_position, 2147483647) END ASC,
  CASE WHEN @by_position::boolean THEN id END ASC,
  id DESC
LIMIT @page_size;

-- name: ClaimDueSoon :many
UPDATE task_items SET due_soon_sent_at = @now::timestamptz
WHERE id IN (
    SELECT t.id FROM task_items t
    WHERE t.status <> 'done' AND t.assignee_id IS NOT NULL AND t.due_at IS NOT NULL
      AND t.due_soon_sent_at IS NULL AND t.due_at > @now::timestamptz AND t.due_at <= @horizon::timestamptz
    ORDER BY t.due_at, t.id
    LIMIT @batch FOR UPDATE SKIP LOCKED
)
RETURNING id, workspace_id, assignee_id, due_at;

-- name: ClaimOverdue :many
UPDATE task_items SET overdue_sent_at = @now::timestamptz
WHERE id IN (
    SELECT t.id FROM task_items t
    WHERE t.status <> 'done' AND t.assignee_id IS NOT NULL AND t.due_at IS NOT NULL
      AND t.overdue_sent_at IS NULL AND t.due_at <= @now::timestamptz
    ORDER BY t.due_at, t.id
    LIMIT @batch FOR UPDATE SKIP LOCKED
)
RETURNING id, workspace_id, assignee_id, due_at;

-- name: ListCardsInColumn :many
SELECT * FROM task_items
WHERE workspace_id = @workspace_id AND project_id = @project_id AND project_column_id = @column_id
ORDER BY project_position NULLS LAST, id;

-- name: UpdateTaskCard :exec
UPDATE task_items
SET project_column_id = @project_column_id, project_position = @project_position,
    status = @status, updated_at = @updated_at
WHERE id = @id AND workspace_id = @workspace_id;

-- name: ListProjectIDsForUser :many
SELECT DISTINCT project_id FROM task_items
WHERE workspace_id = @workspace_id AND project_id IS NOT NULL
  AND (creator_id = @user_id OR assignee_id = @user_id);

-- name: ListProjectCardRefs :many
SELECT project_id, channel_id FROM task_items
WHERE workspace_id = @workspace_id AND project_id = ANY(@project_ids::uuid[]);

-- name: InsertTaskAttachment :one
INSERT INTO task_attachments (id, task_id, workspace_id, uploader_id, object_key, file_name, size, mime_type, created_at)
VALUES (@id, @task_id, @workspace_id, @uploader_id, @object_key, @file_name, @size, @mime_type, @created_at)
RETURNING *;

-- name: GetTaskAttachment :one
SELECT * FROM task_attachments WHERE id = @id AND workspace_id = @workspace_id;

-- name: ListTaskAttachments :many
SELECT * FROM task_attachments WHERE task_id = @task_id ORDER BY created_at, id;

-- name: ListTaskAttachmentsByIDs :many
SELECT * FROM task_attachments WHERE workspace_id = @workspace_id AND id = ANY(@ids::uuid[]);

-- name: ClearTaskAttachments :exec
UPDATE task_attachments SET task_id = NULL WHERE task_id = @task_id;

-- name: SetTaskAttachment :exec
UPDATE task_attachments SET task_id = @task_id WHERE id = @id AND workspace_id = @workspace_id
  AND (task_id IS NULL OR task_id = @task_id);

-- name: NextCardPosition :one
SELECT COALESCE(MAX(project_position) + 1, 0)::integer AS position
FROM task_items WHERE project_column_id = @column_id;

-- name: LockCardColumn :exec
SELECT pg_advisory_xact_lock(hashtextextended(@column_id::text, 0));
