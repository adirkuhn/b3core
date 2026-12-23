-- +goose Up
-- The statement of value added is filed for the year to date only: a single
-- quarter has no depreciation, interest on equity or dividends. Without this
-- flag those zeros would read as real figures.
ALTER TABLE company_flows ADD COLUMN value_added boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE company_flows DROP COLUMN value_added;
