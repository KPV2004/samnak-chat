-- +goose Up
-- Backfills a position for cards already on a board. Down is a no-op: the data
-- change is not reversed (the columns themselves stay).
WITH ranked AS (
  SELECT id,
         ROW_NUMBER() OVER (
           PARTITION BY project_id, project_column_id
           ORDER BY project_position NULLS LAST, id
         ) - 1 AS pos
  FROM task_items
  WHERE project_id IS NOT NULL AND project_column_id IS NOT NULL
)
UPDATE task_items t
SET project_position = r.pos
FROM ranked r
WHERE t.id = r.id AND t.project_position IS DISTINCT FROM r.pos;

-- +goose Down
SELECT 1;
