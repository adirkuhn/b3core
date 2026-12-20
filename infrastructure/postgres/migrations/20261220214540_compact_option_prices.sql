-- Option prices took about 250 bytes per option and session, because every row
-- repeated the ticker, the underlying asset, the type and the style, stored the
-- Greeks and used text keys. Here an option is stored once, and each session
-- keeps only what changes. The Greeks are computed when read, from the
-- volatility and the rate of the day.

-- +goose Up
ALTER TABLE option_quotes RENAME TO option_quotes_old;

CREATE TABLE options (
    -- Each import tries an insert, which uses a number even when the option
    -- exists. At 40,000 options a session that lasts for centuries.
    id         integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ticker     text NOT NULL CHECK (ticker ~ '^[A-Z0-9]{5,12}$'),
    expiry     date NOT NULL,
    underlying text NOT NULL REFERENCES assets (ticker),
    kind       text NOT NULL CHECK (kind IN ('call', 'put')),
    style      text NOT NULL CHECK (style IN ('american', 'european')),
    -- The first and last sessions with a price. A day of an asset reads only
    -- the options that lived on it, and the last quote is found directly.
    first_date date NOT NULL,
    last_date  date NOT NULL CHECK (first_date <= last_date AND last_date <= expiry),
    UNIQUE (ticker, expiry)
);
CREATE INDEX options_chain ON options (underlying, expiry);

-- Prices are whole numbers of 0.0001, the smallest tick of B3, so they stay
-- exact. Some options trade below one cent and index options in points reach
-- hundreds of thousands. The strike belongs to the session because B3 lowers
-- it after dividends. Columns are ordered so that none needs padding.
CREATE TABLE option_prices (
    option_id  integer NOT NULL REFERENCES options (id),
    date       date NOT NULL,
    strike     bigint NOT NULL CHECK (strike > 0),
    open       bigint NOT NULL,
    high       bigint NOT NULL,
    low        bigint NOT NULL,
    close      bigint NOT NULL CHECK (close > 0),
    bid        bigint,
    ask        bigint,
    quantity   bigint NOT NULL,
    volume     bigint NOT NULL,
    volatility double precision CHECK (volatility > 0),
    trades     integer NOT NULL,
    PRIMARY KEY (option_id, date)
);

-- What the code reads: prices in reais, the close of the underlying asset as
-- the spot price and the last Selic rate known on the day.
CREATE VIEW option_quotes WITH (security_invoker = true) AS
SELECT o.ticker, o.expiry, p.date, o.underlying, o.kind, o.style, o.first_date, o.last_date,
       p.strike / 10000.0::float8 AS strike,
       p.open / 10000.0::float8 AS open,
       p.high / 10000.0::float8 AS high,
       p.low / 10000.0::float8 AS low,
       p.close / 10000.0::float8 AS close,
       p.bid / 10000.0::float8 AS bid,
       p.ask / 10000.0::float8 AS ask,
       p.trades, p.quantity,
       p.volume / 10000.0::float8 AS volume,
       b.close AS spot,
       p.volatility,
       r.selic
FROM options o
JOIN option_prices p ON p.option_id = o.id
JOIN daily_bars b ON b.ticker = o.underlying AND b.date = p.date
LEFT JOIN LATERAL (SELECT selic FROM risk_free_rates WHERE date <= p.date ORDER BY date DESC LIMIT 1) r ON true;

-- The newest session names the type and style.
INSERT INTO options (ticker, expiry, underlying, kind, style, first_date, last_date)
SELECT DISTINCT ON (ticker, expiry) ticker, expiry, underlying, kind, style,
       min(date) OVER w, max(date) OVER w
FROM option_quotes_old
WINDOW w AS (PARTITION BY ticker, expiry)
ORDER BY ticker, expiry, date DESC;

INSERT INTO option_prices (option_id, date, strike, open, high, low, close, bid, ask, quantity, volume, volatility, trades)
SELECT o.id, q.date, round(q.strike * 10000), round(q.open * 10000), round(q.high * 10000), round(q.low * 10000),
       round(q.close * 10000), round(q.bid * 10000), round(q.ask * 10000), q.quantity, round(q.volume * 10000),
       q.volatility, q.trades
FROM option_quotes_old q
JOIN options o USING (ticker, expiry);

DROP TABLE option_quotes_old;

GRANT SELECT ON options, option_prices, option_quotes TO b3core_app;
GRANT SELECT ON options, option_prices, option_quotes TO b3core_ingest;
GRANT INSERT, UPDATE ON options, option_prices TO b3core_ingest;

-- +goose Down
-- The Greeks were not kept. Without them the old code must not see a
-- volatility, so both stay empty.
CREATE TABLE option_quotes_old (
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

INSERT INTO option_quotes_old (ticker, expiry, date, underlying, kind, style, strike, open, high, low, close, bid, ask,
    trades, quantity, volume, spot)
SELECT ticker, expiry, date, underlying, kind, style, strike, open, high, low, close, bid, ask, trades, quantity, volume, spot
FROM option_quotes;

DROP VIEW option_quotes;
DROP TABLE option_prices, options;
ALTER TABLE option_quotes_old RENAME TO option_quotes;
ALTER TABLE option_quotes RENAME CONSTRAINT option_quotes_old_pkey TO option_quotes_pkey;
CREATE INDEX option_quotes_chain ON option_quotes (underlying, date, expiry);

GRANT SELECT ON option_quotes TO b3core_app;
GRANT SELECT, INSERT, UPDATE ON option_quotes TO b3core_ingest;
