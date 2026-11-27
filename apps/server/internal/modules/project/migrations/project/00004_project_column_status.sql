-- +goose Up
ALTER TABLE project_columns
  ADD CONSTRAINT project_columns_status_key_check
  CHECK (status_key IS NULL OR status_key IN ('todo', 'doing', 'done'));

CREATE INDEX project_columns_status_idx
  ON project_columns (project_id, status_key, position)
  WHERE status_key IS NOT NULL;

-- Bind only untouched default columns: the name and position must match the
-- app's defaults, so a renamed or custom board keeps its free-name columns.
WITH defaults(name, status_key, position) AS (
  VALUES ('To do', 'todo', 0), ('In progress', 'doing', 1), ('Done', 'done', 2)
)
UPDATE project_columns c
SET status_key = d.status_key
FROM defaults d
WHERE lower(trim(c.name)) = lower(d.name)
  AND c.position = d.position
  AND c.status_key IS NULL;

-- +goose Down
-- Reset only rows that still carry the value the backfill wrote. A key the
-- user changed after the migration differs from the default and is kept.
UPDATE project_columns c
SET status_key = NULL
FROM (VALUES ('To do', 'todo', 0), ('In progress', 'doing', 1), ('Done', 'done', 2)) AS d(name, key, position)
WHERE lower(trim(c.name)) = lower(d.name) AND c.position = d.position AND c.status_key = d.key;

DROP INDEX project_columns_status_idx;
ALTER TABLE project_columns DROP CONSTRAINT project_columns_status_key_check;
