-- +goose Up
-- The exchange raises this number when a share goes without a right, such as a
-- split. It tells a corporate action from a crash.
ALTER TABLE daily_bars ADD COLUMN distribution integer NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE daily_bars DROP COLUMN distribution;
