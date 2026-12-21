-- +goose Up
-- A user may save any number of strategies built by hand on a day; the
-- engine still suggests each structure once.
ALTER TABLE suggestions DROP CONSTRAINT suggestions_user_id_underlying_date_structure_key;
CREATE UNIQUE INDEX suggestions_engine_once ON suggestions (user_id, underlying, date, structure) WHERE structure <> 'custom';

-- +goose Down
DELETE FROM suggestions WHERE structure = 'custom';
DROP INDEX suggestions_engine_once;
ALTER TABLE suggestions ADD CONSTRAINT suggestions_user_id_underlying_date_structure_key UNIQUE (user_id, underlying, date, structure);
