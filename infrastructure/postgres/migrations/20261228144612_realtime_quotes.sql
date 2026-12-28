-- The quotes that a user's own Profit Pro sends through its RTD server, for
-- the shares and options the user follows. They come under the user's
-- licence of Profit, so they stay with the user: no other user and no market
-- data route reads them. realtime_quotes keeps the newest quote of each
-- ticker, which an older quote never replaces; realtime_quote_minutes keeps
-- the last quote of each minute, for calculations, until the retention of
-- realtime data prunes it.

-- +goose Up
CREATE TABLE realtime_quotes (
    tenant_id      uuid NOT NULL,
    user_id        uuid NOT NULL,
    ticker         text NOT NULL CHECK (ticker ~ '^[A-Z][A-Z0-9]{3}[0-9]{1,2}$' OR ticker ~ '^[A-Z][A-Z0-9]{3}[A-X][0-9]{1,4}(W[0-9]|[A-Z])?$'),
    source         text NOT NULL CHECK (source IN ('profit')),
    last           double precision CHECK (last > 0 AND last <= 1e6),
    bid            double precision CHECK (bid > 0 AND bid <= 1e6),
    ask            double precision CHECK (ask > 0 AND ask <= 1e6),
    open           double precision CHECK (open > 0 AND open <= 1e6),
    high           double precision CHECK (high > 0 AND high <= 1e6),
    low            double precision CHECK (low > 0 AND low <= 1e6),
    previous_close double precision CHECK (previous_close > 0 AND previous_close <= 1e6),
    volume         double precision CHECK (volume >= 0),
    trades         bigint CHECK (trades >= 0),
    traded_at      timestamptz,
    quoted_at      timestamptz NOT NULL,
    received_at    timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, user_id, ticker),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX realtime_quotes_age ON realtime_quotes (tenant_id, user_id, quoted_at);

CREATE TABLE realtime_quote_minutes (LIKE realtime_quotes INCLUDING CONSTRAINTS);
ALTER TABLE realtime_quote_minutes
    ADD COLUMN minute timestamptz NOT NULL CHECK (date_trunc('minute', minute) = minute),
    ADD PRIMARY KEY (tenant_id, user_id, ticker, minute),
    ADD FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE;
CREATE INDEX realtime_quote_minutes_age ON realtime_quote_minutes (tenant_id, user_id, minute);

ALTER TABLE realtime_quotes ENABLE ROW LEVEL SECURITY;
ALTER TABLE realtime_quotes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON realtime_quotes TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON realtime_quotes TO b3core_app;

ALTER TABLE realtime_quote_minutes ENABLE ROW LEVEL SECURITY;
ALTER TABLE realtime_quote_minutes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON realtime_quote_minutes TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON realtime_quote_minutes TO b3core_app;

-- A notification of the session may come from the quotes of Profit.
ALTER TABLE notifications
    DROP CONSTRAINT notifications_source_check,
    ADD CONSTRAINT notifications_source_check CHECK (source IN ('b3_delayed', 'mt5', 'profit'));

-- +goose Down
DELETE FROM notifications WHERE source = 'profit';
ALTER TABLE notifications
    DROP CONSTRAINT notifications_source_check,
    ADD CONSTRAINT notifications_source_check CHECK (source IN ('b3_delayed', 'mt5'));
DROP TABLE realtime_quote_minutes;
DROP TABLE realtime_quotes;
