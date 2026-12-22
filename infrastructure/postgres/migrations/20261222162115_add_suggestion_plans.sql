-- How to manage a suggestion and what it can earn against its capital and the
-- CDI. Suggestions made before have neither, and returns are absent when the
-- profit has no limit.

-- +goose Up
ALTER TABLE suggestions
    ADD COLUMN plan    jsonb CHECK (jsonb_typeof(plan) = 'object'),
    ADD COLUMN returns jsonb CHECK (jsonb_typeof(returns) = 'object');

-- +goose Down
ALTER TABLE suggestions DROP COLUMN plan, DROP COLUMN returns;
