-- The 5-minute bars that a user's own MetaTrader 5 sends for the shares of the
-- watchlist. They come from the user's broker, so they stay with the user: no
-- other user and no public route reads them. A key of the realtime kind may
-- only send them. The quotes job finds, through watched_option_tickers, the
-- options of the ideas whose entry a user follows, so that it prices them
-- from the delayed quotes of B3 during the session.

-- +goose Up
CREATE TABLE realtime_bars (
    tenant_id   uuid NOT NULL,
    user_id     uuid NOT NULL,
    ticker      text NOT NULL CHECK (ticker ~ '^[A-Z][A-Z0-9]{3}[0-9]{1,2}$'),
    at          timestamptz NOT NULL CHECK (extract(epoch FROM at)::bigint % 300 = 0),
    open        double precision NOT NULL CHECK (open > 0 AND open <= 1e6),
    high        double precision NOT NULL CHECK (high > 0 AND high <= 1e6),
    low         double precision NOT NULL CHECK (low > 0 AND low <= 1e6),
    close       double precision NOT NULL CHECK (close > 0 AND close <= 1e6),
    volume      bigint NOT NULL CHECK (volume >= 0),
    received_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, user_id, ticker, at),
    CHECK (low <= open AND low <= close AND high >= open AND high >= close),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX realtime_bars_age ON realtime_bars (tenant_id, user_id, at);

ALTER TABLE realtime_bars ENABLE ROW LEVEL SECURITY;
ALTER TABLE realtime_bars FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON realtime_bars TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON realtime_bars TO b3core_app;

ALTER TABLE api_keys
    DROP CONSTRAINT api_keys_access_check,
    ADD CONSTRAINT api_keys_access_check CHECK (access IN ('read', 'write', 'realtime'));

-- A notification of the session names the prices it read and their time.
-- It shares notifications_once with the one after the session, so each is
-- told once a day.
ALTER TABLE notifications
    ADD COLUMN source    text CHECK (source IN ('b3_delayed', 'mt5')),
    ADD COLUMN quoted_at timestamptz,
    ADD CONSTRAINT notifications_source CHECK ((source IS NULL) = (quoted_at IS NULL));

-- Delayed quotes of options, which are not assets. Market data, so no tenant.
CREATE TABLE option_delayed_quotes (
    ticker     text PRIMARY KEY CHECK (ticker ~ '^[A-Z][A-Z0-9]{3}[A-X][0-9]{1,4}[A-Z]?$'),
    price      double precision NOT NULL CHECK (price > 0),
    open       double precision NOT NULL,
    high       double precision NOT NULL,
    low        double precision NOT NULL,
    change     double precision NOT NULL,
    fetched_at timestamptz NOT NULL
);
GRANT SELECT ON option_delayed_quotes TO b3core_app;
GRANT SELECT, INSERT, UPDATE ON option_delayed_quotes TO b3core_ingest;

-- The tickers in the legs of the latest ideas whose entry some user follows:
-- options and their shares. They are public; the function tells nothing of
-- who follows them.
-- +goose StatementBegin
CREATE FUNCTION watched_option_tickers(most integer)
RETURNS SETOF text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp
AS $$
    SELECT DISTINCT leg->>'ticker'
    FROM (SELECT DISTINCT e.ticker, e.structure FROM public.watch_entries e) followed
    JOIN public.strategy_scenarios s ON s.underlying = followed.ticker AND s.structure = followed.structure
        AND s.date = (SELECT max(date) FROM public.strategy_scenarios WHERE prob_theoretical IS NOT NULL)
    CROSS JOIN LATERAL jsonb_array_elements(s.legs) leg
    WHERE leg->>'instrument' IN ('call', 'put') AND leg->>'ticker' ~ '^[A-Z][A-Z0-9]{3}[A-X][0-9]{1,4}[A-Z]?$'
        OR leg->>'instrument' = 'stock' AND leg->>'ticker' ~ '^[A-Z][A-Z0-9]{3}[0-9]{1,2}$'
    ORDER BY 1
    LIMIT least(greatest(most, 0), 100)
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION watched_option_tickers(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION watched_option_tickers(integer) TO b3core_ingest;

-- +goose Down
DROP FUNCTION watched_option_tickers(integer);
DROP TABLE option_delayed_quotes;
ALTER TABLE notifications DROP COLUMN quoted_at, DROP COLUMN source;
DELETE FROM api_keys WHERE access = 'realtime';
ALTER TABLE api_keys
    DROP CONSTRAINT api_keys_access_check,
    ADD CONSTRAINT api_keys_access_check CHECK (access IN ('read', 'write'));
DROP TABLE realtime_bars;
