-- The scan keeps every setup. A re-entry in a Bollinger band has no level
-- that a close confirms, so it has neither a level nor a status.

-- +goose Up
ALTER TABLE chart_signals ALTER COLUMN level DROP NOT NULL, ALTER COLUMN status DROP NOT NULL,
    ADD CONSTRAINT chart_signals_level_of_setup
        CHECK ((setup = 'bollinger_reentry') = (level IS NULL) AND (level IS NULL) = (status IS NULL));

-- +goose Down
DELETE FROM chart_signals WHERE level IS NULL;
ALTER TABLE chart_signals DROP CONSTRAINT chart_signals_level_of_setup,
    ALTER COLUMN level SET NOT NULL, ALTER COLUMN status SET NOT NULL;
