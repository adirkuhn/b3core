-- What the last scan of the swing trades says about each share: its ideas, or
-- why it has none. It is market data, the same for every tenant, so the table
-- has no RLS. The ingest role replaces it after each session and the
-- application role reads it.

-- +goose Up
CREATE TABLE swing_readings (
    ticker     text PRIMARY KEY CHECK (ticker ~ '^[A-Z0-9]{4,12}$'),
    session    date NOT NULL,
    close      double precision NOT NULL CHECK (close >= 0),
    ideas      jsonb NOT NULL CHECK (jsonb_typeof(ideas) = 'array'),
    missing    jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((jsonb_array_length(ideas) = 0) = (missing IS NOT NULL))
);

GRANT SELECT ON swing_readings TO b3core_app;
GRANT SELECT, INSERT, DELETE ON swing_readings TO b3core_ingest;

-- +goose Down
DROP TABLE swing_readings;
