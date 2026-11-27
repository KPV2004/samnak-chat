-- +goose Up
ALTER TABLE helpdesk_history DROP CONSTRAINT helpdesk_history_action_check;
ALTER TABLE helpdesk_history ADD CONSTRAINT helpdesk_history_action_check CHECK (action IN (
    'created', 'assigned', 'status_changed', 'priority_changed', 'category_changed', 'project_changed', 'commented'));

-- +goose Down
-- Rows that use the new action must fit the old constraint. They are folded
-- into priority_changed, the closest existing change, rather than dropped.
UPDATE helpdesk_history SET action = 'priority_changed' WHERE action = 'project_changed';
ALTER TABLE helpdesk_history DROP CONSTRAINT helpdesk_history_action_check;
ALTER TABLE helpdesk_history ADD CONSTRAINT helpdesk_history_action_check CHECK (action IN (
    'created', 'assigned', 'status_changed', 'priority_changed', 'category_changed', 'commented'));
