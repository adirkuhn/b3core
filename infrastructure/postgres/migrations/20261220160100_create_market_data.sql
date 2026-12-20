-- Market data is the same for everybody, so these tables have no tenant.
-- Only the ingest role may write.

-- +goose Up
CREATE TABLE assets (
    ticker     text PRIMARY KEY CHECK (ticker ~ '^[A-Z0-9]{5,12}$'),
    isin       text NOT NULL,
    name       text NOT NULL,
    class      text NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('stock', 'fund', 'bdr', 'index')),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE daily_bars (
    ticker     text NOT NULL REFERENCES assets (ticker),
    date       date NOT NULL,
    open       double precision NOT NULL,
    high       double precision NOT NULL,
    low        double precision NOT NULL,
    close      double precision NOT NULL CHECK (close > 0),
    average    double precision NOT NULL,
    trades     integer NOT NULL,
    quantity   bigint NOT NULL,
    volume     double precision NOT NULL,
    -- Implied volatility of options at the money, when any were traded.
    volatility double precision CHECK (volatility > 0),
    PRIMARY KEY (ticker, date)
);
CREATE INDEX daily_bars_date_volume ON daily_bars (date, volume DESC);

CREATE TABLE option_quotes (
    ticker     text NOT NULL CHECK (ticker ~ '^[A-Z0-9]{5,12}$'),
    expiry     date NOT NULL,
    date       date NOT NULL CHECK (date <= expiry),
    underlying text NOT NULL REFERENCES assets (ticker),
    kind       text NOT NULL CHECK (kind IN ('call', 'put')),
    style      text NOT NULL CHECK (style IN ('american', 'european')),
    strike     double precision NOT NULL CHECK (strike > 0),
    open       double precision NOT NULL,
    high       double precision NOT NULL,
    low        double precision NOT NULL,
    close      double precision NOT NULL CHECK (close > 0),
    bid        double precision,
    ask        double precision,
    trades     integer NOT NULL,
    quantity   bigint NOT NULL,
    volume     double precision NOT NULL,
    spot       double precision NOT NULL,
    volatility double precision CHECK (volatility > 0),
    delta      double precision,
    gamma      double precision,
    theta      double precision,
    vega       double precision,
    PRIMARY KEY (ticker, expiry, date)
);
CREATE INDEX option_quotes_chain ON option_quotes (underlying, date, expiry);

-- Per year, such as 0.1365 for 13.65%.
CREATE TABLE risk_free_rates (
    date  date PRIMARY KEY,
    selic double precision NOT NULL,
    cdi   double precision
);

CREATE TABLE delayed_quotes (
    ticker     text PRIMARY KEY REFERENCES assets (ticker),
    price      double precision NOT NULL CHECK (price > 0),
    open       double precision NOT NULL,
    high       double precision NOT NULL,
    low        double precision NOT NULL,
    change     double precision NOT NULL,
    fetched_at timestamptz NOT NULL
);

GRANT SELECT ON assets, daily_bars, option_quotes, risk_free_rates, delayed_quotes TO b3core_app;
GRANT SELECT, INSERT, UPDATE ON assets, daily_bars, option_quotes, risk_free_rates, delayed_quotes TO b3core_ingest;

-- +goose Down
DROP TABLE delayed_quotes, risk_free_rates, option_quotes, daily_bars, assets;
