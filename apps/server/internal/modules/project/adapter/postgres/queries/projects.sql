-- name: InsertProject :one
INSERT INTO project_projects (id, workspace_id, name, description, status, due_at, created_by, created_at, updated_at)
VALUES (@id, @workspace_id, @name, @description, @status, @due_at, @created_by, @created_at, @updated_at)
RETURNING *;

-- name: GetProject :one
SELECT * FROM project_projects WHERE id = @id AND workspace_id = @workspace_id;

-- name: ListProjects :many
SELECT * FROM project_projects
WHERE workspace_id = @workspace_id
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (CASE @archived::text
        WHEN 'archived' THEN archived_at IS NOT NULL
        WHEN 'all' THEN TRUE
        ELSE archived_at IS NULL
      END)
ORDER BY created_at DESC;

-- name: UpdateProject :one
UPDATE project_projects
SET name = @name, description = @description, status = @status, due_at = @due_at, updated_at = @updated_at
WHERE id = @id AND workspace_id = @workspace_id
RETURNING *;

-- name: ArchiveProject :exec
UPDATE project_projects SET archived_at = COALESCE(archived_at, @archived_at), updated_at = @updated_at
WHERE id = @id AND workspace_id = @workspace_id;

-- name: RestoreProject :exec
UPDATE project_projects SET archived_at = NULL, updated_at = @updated_at
WHERE id = @id AND workspace_id = @workspace_id;

-- name: InsertColumn :one
INSERT INTO project_columns (id, project_id, name, position, status_key, created_at)
VALUES (@id, @project_id, @name, @position, @status_key, @created_at)
RETURNING *;

-- name: ListColumns :many
SELECT * FROM project_columns WHERE project_id = @project_id ORDER BY position;

-- name: GetColumn :one
SELECT * FROM project_columns WHERE id = @id AND project_id = @project_id;

-- name: UpdateColumn :one
UPDATE project_columns SET name = @name, status_key = @status_key WHERE id = @id AND project_id = @project_id RETURNING *;

-- name: DeleteColumn :exec
DELETE FROM project_columns WHERE id = @id AND project_id = @project_id;

-- name: ReorderColumns :exec
UPDATE project_columns SET position = @position WHERE id = @id AND project_id = @project_id;

-- name: CountColumns :one
SELECT count(*) FROM project_columns WHERE project_id = @project_id;
-- name: FirstColumnForStatus :one
SELECT * FROM project_columns
WHERE project_id = @project_id AND status_key = @status_key
ORDER BY position
LIMIT 1;
