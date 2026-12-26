-- +goose Up
-- What a suggestion wants from the price, whether the chart agrees and when
-- to enter. Suggestions made before it have none.
ALTER TABLE suggestions ADD COLUMN outlook jsonb CHECK (outlook IS NULL OR jsonb_typeof(outlook) = 'object');

-- +goose Down
ALTER TABLE suggestions DROP COLUMN outlook;
