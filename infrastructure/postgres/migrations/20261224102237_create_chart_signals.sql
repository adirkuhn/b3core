-- The setups that the scan after each session finds in liquid shares. It is
-- market data, the same for every tenant, so the table has no RLS. The ingest
-- role writes it and the application role reads it.

-- +goose Up
CREATE TABLE chart_signals (
    ticker        text NOT NULL CHECK (ticker ~ '^[A-Z0-9]{4,12}$'),
    setup         text NOT NULL CHECK (setup IN ('bollinger_reentry', 'rsi_early_breakout', 'rsi_divergence')),
    direction     text NOT NULL CHECK (direction IN ('bullish', 'bearish')),
    date          date NOT NULL,
    level         double precision NOT NULL CHECK (level > 0),
    status        text NOT NULL CHECK (status IN ('pending', 'confirmed')),
    confirmed_on  date CHECK ((status = 'confirmed') = (confirmed_on IS NOT NULL) AND (confirmed_on IS NULL OR confirmed_on > date)),
    -- The line of the RSI that was broken, from its first swing to the setup.
    line_from     date CHECK (line_from IS NULL OR line_from < date),
    line_from_rsi double precision CHECK (line_from_rsi BETWEEN 0 AND 100),
    line_to_rsi   double precision CHECK (line_to_rsi BETWEEN 0 AND 100),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ticker, setup, direction, date),
    CHECK ((line_from IS NULL) = (line_from_rsi IS NULL) AND (line_from IS NULL) = (line_to_rsi IS NULL))
);
CREATE INDEX chart_signals_date ON chart_signals (date DESC);

GRANT SELECT ON chart_signals TO b3core_app;
GRANT SELECT, INSERT, UPDATE ON chart_signals TO b3core_ingest;

-- +goose Down
DROP TABLE chart_signals;
