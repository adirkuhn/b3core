-- What each user wants to hear about the signals of the scan, the
-- notifications it led to and the Telegram chat they go to. The worker finds
-- the tenants to tell through alert_tenants, and the user of a linking code
-- through telegram_code_owner: both run as their owner and return only ids.

-- +goose Up
CREATE TABLE alert_rules (
    tenant_id  uuid NOT NULL,
    user_id    uuid NOT NULL,
    bullish    boolean NOT NULL,
    bearish    boolean NOT NULL,
    tickers    text[] NOT NULL DEFAULT '{}' CHECK (cardinality(tickers) <= 50),
    on_confirm boolean NOT NULL,
    telegram   boolean NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id),
    CHECK (bullish OR bearish),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE notifications (
    id           uuid PRIMARY KEY,
    tenant_id    uuid NOT NULL,
    user_id      uuid NOT NULL,
    kind         text NOT NULL CHECK (kind IN ('detected', 'confirmed')),
    ticker       text NOT NULL CHECK (ticker ~ '^[A-Z0-9]{4,12}$'),
    setup        text NOT NULL CHECK (setup IN ('bollinger_reentry', 'rsi_early_breakout', 'rsi_divergence')),
    direction    text NOT NULL CHECK (direction IN ('bullish', 'bearish')),
    date         date NOT NULL,
    level        double precision NOT NULL,
    confirmed_on date CHECK ((kind = 'confirmed') = (confirmed_on IS NOT NULL)),
    created_at   timestamptz NOT NULL DEFAULT now(),
    read_at      timestamptz,
    UNIQUE (tenant_id, user_id, ticker, setup, direction, date, kind),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX notifications_user ON notifications (tenant_id, user_id, created_at DESC);

CREATE TABLE telegram_links (
    tenant_id uuid NOT NULL,
    user_id   uuid NOT NULL,
    chat_id   bigint NOT NULL,
    linked_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);

-- Only the SHA-256 of a code is kept.
CREATE TABLE telegram_codes (
    code_hash  bytea PRIMARY KEY CHECK (length(code_hash) = 32),
    tenant_id  uuid NOT NULL,
    user_id    uuid NOT NULL,
    expires_at timestamptz NOT NULL,
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX telegram_codes_user ON telegram_codes (tenant_id, user_id);

ALTER TABLE alert_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE alert_rules FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON alert_rules TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
ALTER TABLE notifications ENABLE ROW LEVEL SECURITY;
ALTER TABLE notifications FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON notifications TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
ALTER TABLE telegram_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE telegram_links FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON telegram_links TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
ALTER TABLE telegram_codes ENABLE ROW LEVEL SECURITY;
ALTER TABLE telegram_codes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON telegram_codes TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

GRANT SELECT, INSERT, UPDATE, DELETE ON alert_rules TO b3core_app;
GRANT SELECT, INSERT, UPDATE (read_at) ON notifications TO b3core_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON telegram_links TO b3core_app;
GRANT SELECT, INSERT, DELETE ON telegram_codes TO b3core_app;

-- +goose StatementBegin
CREATE FUNCTION alert_tenants(wanted_ticker text, wanted_direction text, confirmation boolean)
RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp
AS $$
    SELECT DISTINCT r.tenant_id FROM public.alert_rules r
    WHERE (wanted_direction = 'bullish' AND r.bullish OR wanted_direction = 'bearish' AND r.bearish)
      AND (cardinality(r.tickers) = 0 OR wanted_ticker = ANY (r.tickers))
      AND (NOT confirmation OR r.on_confirm)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION telegram_code_owner(wanted bytea)
RETURNS TABLE (tenant_id uuid, user_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp
AS $$
    SELECT c.tenant_id, c.user_id FROM public.telegram_codes c WHERE c.code_hash = wanted AND c.expires_at > now()
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION alert_tenants(text, text, boolean), telegram_code_owner(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION alert_tenants(text, text, boolean), telegram_code_owner(bytea) TO b3core_app;

-- +goose Down
DROP FUNCTION telegram_code_owner(bytea);
DROP FUNCTION alert_tenants(text, text, boolean);
DROP TABLE telegram_codes, telegram_links, notifications, alert_rules;
