-- Candles of five minutes, the same for everybody, so without a tenant. A row
-- holds the whole session of an asset, because a row per candle would take
-- several times the space. Prices are whole numbers of 0.001, as B3 publishes
-- trades, and volumes are thousandths of a real.

-- +goose Up
CREATE TABLE intraday_bars (
    ticker     text NOT NULL REFERENCES assets (ticker),
    date       date NOT NULL,
    -- Minutes since midnight in São Paulo at the start of each candle.
    minutes    smallint[] NOT NULL CHECK (cardinality(minutes) BETWEEN 1 AND 288),
    opens      integer[] NOT NULL CHECK (cardinality(opens) = cardinality(minutes)),
    highs      integer[] NOT NULL CHECK (cardinality(highs) = cardinality(minutes)),
    lows       integer[] NOT NULL CHECK (cardinality(lows) = cardinality(minutes)),
    closes     integer[] NOT NULL CHECK (cardinality(closes) = cardinality(minutes)),
    trades     integer[] NOT NULL CHECK (cardinality(trades) = cardinality(minutes)),
    quantities bigint[] NOT NULL CHECK (cardinality(quantities) = cardinality(minutes)),
    volumes    bigint[] NOT NULL CHECK (cardinality(volumes) = cardinality(minutes)),
    PRIMARY KEY (ticker, date)
);

GRANT SELECT ON intraday_bars TO b3core_app;
GRANT SELECT, INSERT, UPDATE ON intraday_bars TO b3core_ingest;

-- +goose Down
DROP TABLE intraday_bars;
DELETE FROM b3_file_sessions WHERE file = 'TRADES';
