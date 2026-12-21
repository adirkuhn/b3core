-- Candles of today from the delayed prices of B3, one row per asset that each
-- update replaces. They are the same for everybody, so without a tenant. They
-- know no trades, and stay apart from the official candles, which replace them
-- after the session. Units are those of intraday_bars.

-- +goose Up
CREATE TABLE provisional_bars (
    ticker     text PRIMARY KEY REFERENCES assets (ticker),
    date       date NOT NULL,
    minutes    smallint[] NOT NULL CHECK (cardinality(minutes) BETWEEN 1 AND 288),
    opens      integer[] NOT NULL CHECK (cardinality(opens) = cardinality(minutes)),
    highs      integer[] NOT NULL CHECK (cardinality(highs) = cardinality(minutes)),
    lows       integer[] NOT NULL CHECK (cardinality(lows) = cardinality(minutes)),
    closes     integer[] NOT NULL CHECK (cardinality(closes) = cardinality(minutes)),
    fetched_at timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT ON provisional_bars TO b3core_app;
GRANT SELECT, INSERT, UPDATE ON provisional_bars TO b3core_ingest;

-- +goose Down
DROP TABLE provisional_bars;
