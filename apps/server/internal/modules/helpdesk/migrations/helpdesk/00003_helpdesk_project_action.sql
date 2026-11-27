-- +goose Up
ALTER TABLE helpdesk_history DROP CONSTRAINT helpdesk_history_action_check;
ALTER TABLE helpdesk_history ADD CONSTRAINT helpdesk_history_action_check CHECK (action IN (
    'created', 'assigned', 'status_changed', 'priority_changed', 'category_changed', 'project_changed', 'commented'));

-- +goose Down
ALTER TABLE helpdesk_history DROP CONSTRAINT helpdesk_history_action_check;
ALTER TABLE helpdesk_history ADD CONSTRAINT helpdesk_history_action_check CHECK (action IN (
    'created', 'assigned', 'status_changed', 'priority_changed', 'category_changed', 'commented'));
