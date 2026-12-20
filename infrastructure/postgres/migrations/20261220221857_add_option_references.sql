-- PE and PR of B3 add the reference premium and volatility, the open interest
-- and the best offers of options, also of those that were not traded. Such a
-- session has a row without trade prices. b3_file_sessions tells which file
-- was imported for which session.

-- +goose Up
ALTER TABLE option_prices
    ALTER open DROP NOT NULL,
    ALTER high DROP NOT NULL,
    ALTER low DROP NOT NULL,
    ALTER close DROP NOT NULL,
    ALTER quantity SET DEFAULT 0,
    ALTER volume SET DEFAULT 0,
    ALTER trades SET DEFAULT 0,
    -- Units as in the other prices: whole numbers of 0.0001.
    ADD open_interest bigint CHECK (open_interest >= 0),
    ADD reference_premium bigint CHECK (reference_premium >= 0),
    ADD reference_volatility double precision CHECK (reference_volatility > 0),
    ADD CONSTRAINT option_prices_untraded CHECK (
        close IS NOT NULL OR open IS NULL AND high IS NULL AND low IS NULL AND trades = 0 AND quantity = 0 AND volume = 0);

CREATE TABLE b3_file_sessions (
    file        text NOT NULL CHECK (file ~ '^[A-Z]{2,12}$'),
    date        date NOT NULL,
    records     integer NOT NULL CHECK (records >= 0),
    versions    integer NOT NULL CHECK (versions > 0),
    imported_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (file, date)
);

CREATE OR REPLACE VIEW option_quotes WITH (security_invoker = true) AS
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
       r.selic,
       p.open_interest,
       p.reference_premium / 10000.0::float8 AS reference_premium,
       p.reference_volatility
FROM options o
JOIN option_prices p ON p.option_id = o.id
JOIN daily_bars b ON b.ticker = o.underlying AND b.date = p.date
LEFT JOIN LATERAL (SELECT selic FROM risk_free_rates WHERE date <= p.date ORDER BY date DESC LIMIT 1) r ON true;

-- Jobs of files are named after them, such as b3_pe.
ALTER TABLE job_runs
    DROP CONSTRAINT job_runs_job_check,
    ADD CONSTRAINT job_runs_job_check CHECK (job ~ '^[a-z][a-z0-9_]*$');

GRANT SELECT ON b3_file_sessions TO b3core_app;
GRANT SELECT, INSERT, UPDATE ON b3_file_sessions TO b3core_ingest;

-- +goose Down
DELETE FROM job_runs WHERE job !~ '^[a-z][a-z_]*$';
ALTER TABLE job_runs
    DROP CONSTRAINT job_runs_job_check,
    ADD CONSTRAINT job_runs_job_check CHECK (job ~ '^[a-z][a-z_]*$');

DROP TABLE b3_file_sessions;

DROP VIEW option_quotes;
DELETE FROM option_prices WHERE close IS NULL;
ALTER TABLE option_prices
    DROP CONSTRAINT option_prices_untraded,
    DROP open_interest,
    DROP reference_premium,
    DROP reference_volatility,
    ALTER open SET NOT NULL,
    ALTER high SET NOT NULL,
    ALTER low SET NOT NULL,
    ALTER close SET NOT NULL,
    ALTER quantity DROP DEFAULT,
    ALTER volume DROP DEFAULT,
    ALTER trades DROP DEFAULT;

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

GRANT SELECT ON option_quotes TO b3core_app, b3core_ingest;
