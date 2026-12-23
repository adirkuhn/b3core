-- +goose Up
-- The whole idea of each scenario, so that the ideas of the latest session
-- can be listed for everyone. Scenarios made before have none.
ALTER TABLE strategy_scenarios
    ADD COLUMN levels           jsonb CHECK (jsonb_typeof(levels) = 'object'),
    ADD COLUMN plan             jsonb CHECK (jsonb_typeof(plan) = 'object'),
    ADD COLUMN returns          jsonb CHECK (jsonb_typeof(returns) = 'object'),
    ADD COLUMN prob_chart       double precision CHECK (prob_chart BETWEEN 0 AND 1),
    ADD COLUMN prob_theoretical double precision CHECK (prob_theoretical BETWEEN 0 AND 1);

-- +goose Down
ALTER TABLE strategy_scenarios
    DROP COLUMN levels, DROP COLUMN plan, DROP COLUMN returns, DROP COLUMN prob_chart, DROP COLUMN prob_theoretical;
