-- +goose Up
ALTER TABLE helpdesk_tickets ADD COLUMN project_id uuid;
CREATE INDEX helpdesk_tickets_project_idx ON helpdesk_tickets (workspace_id, project_id, id DESC);

-- +goose Down
DROP INDEX helpdesk_tickets_project_idx;
ALTER TABLE helpdesk_tickets DROP COLUMN IF EXISTS project_id;
