-- The shares each user watches, with the prices to buy and sell and the
-- entries of structures to follow, and the notifications they lead to. The
-- worker finds the tenants to check through watch_tenants, which runs as its
-- owner and returns only ids.

-- +goose Up
CREATE TABLE watch_items (
    tenant_id  uuid NOT NULL,
    user_id    uuid NOT NULL,
    ticker     text NOT NULL CHECK (ticker ~ '^[A-Z][A-Z0-9]{3}[0-9]{1,2}$'),
    buy_below  double precision CHECK (buy_below > 0 AND buy_below <= 1e6),
    sell_above double precision CHECK (sell_above > 0 AND sell_above <= 1e6),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id, ticker),
    CHECK (buy_below IS NULL OR sell_above IS NULL OR buy_below < sell_above),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);

-- target is the net price, negative for a credit.
CREATE TABLE watch_entries (
    tenant_id  uuid NOT NULL,
    user_id    uuid NOT NULL,
    ticker     text NOT NULL,
    structure  text NOT NULL CHECK (structure ~ '^[a-z][a-z_]{2,39}$' AND structure <> 'custom'),
    target     double precision NOT NULL CHECK (abs(target) <= 1e6),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id, ticker, structure),
    FOREIGN KEY (tenant_id, user_id, ticker) REFERENCES watch_items (tenant_id, user_id, ticker) ON DELETE CASCADE
);

ALTER TABLE watch_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE watch_items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON watch_items TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
ALTER TABLE watch_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE watch_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON watch_entries TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON watch_items, watch_entries TO b3core_app;

-- +goose StatementBegin
CREATE FUNCTION watch_tenants()
RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp
AS $$
    SELECT DISTINCT i.tenant_id FROM public.watch_items i
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION watch_tenants() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION watch_tenants() TO b3core_app;

-- What a user hears about the watchlist. The rule may ask for it alone.
ALTER TABLE alert_rules
    ADD COLUMN watch_levels boolean NOT NULL DEFAULT true,
    ADD COLUMN watch_setups boolean NOT NULL DEFAULT true,
    ADD COLUMN watch_ideas  boolean NOT NULL DEFAULT true,
    DROP CONSTRAINT alert_rules_check,
    ADD CONSTRAINT alert_rules_asks_for_something CHECK (bullish OR bearish OR watch_levels OR watch_setups OR watch_ideas);

-- A notification tells a signal, a level reached or an idea.
ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_check,
    DROP CONSTRAINT notifications_tenant_id_user_id_ticker_setup_direction_date_key,
    ALTER COLUMN setup DROP NOT NULL,
    ALTER COLUMN direction DROP NOT NULL,
    ALTER COLUMN level DROP NOT NULL,
    ADD COLUMN mark      text CHECK (mark IN ('buy_below', 'sell_above')),
    ADD COLUMN price     double precision,
    ADD COLUMN structure text CHECK (structure ~ '^[a-z][a-z_]{2,39}$'),
    ADD COLUMN cost      double precision,
    ADD COLUMN expiry    date,
    ADD CONSTRAINT notifications_kind_check CHECK (
        kind IN ('detected', 'confirmed') AND setup IS NOT NULL AND direction IS NOT NULL AND mark IS NULL AND structure IS NULL
        OR kind = 'level_reached' AND mark IS NOT NULL AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL AND structure IS NULL
        OR kind IN ('idea_new', 'entry_reached') AND structure IS NOT NULL AND cost IS NOT NULL AND expiry IS NOT NULL
            AND (kind = 'idea_new' OR level IS NOT NULL) AND setup IS NULL AND mark IS NULL),
    ADD CONSTRAINT notifications_once UNIQUE NULLS NOT DISTINCT (tenant_id, user_id, kind, ticker, date, setup, direction, mark, structure);

-- +goose Down
DELETE FROM notifications WHERE kind NOT IN ('detected', 'confirmed');
ALTER TABLE notifications
    DROP CONSTRAINT notifications_once,
    DROP CONSTRAINT notifications_kind_check,
    DROP COLUMN mark, DROP COLUMN price, DROP COLUMN structure, DROP COLUMN cost, DROP COLUMN expiry,
    ALTER COLUMN setup SET NOT NULL, ALTER COLUMN direction SET NOT NULL,
    ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('detected', 'confirmed')),
    ADD CONSTRAINT notifications_tenant_id_user_id_ticker_setup_direction_date_key UNIQUE (tenant_id, user_id, ticker, setup, direction, date, kind);
UPDATE notifications SET level = 0 WHERE level IS NULL;
ALTER TABLE notifications ALTER COLUMN level SET NOT NULL;
DELETE FROM alert_rules WHERE NOT (bullish OR bearish);
ALTER TABLE alert_rules
    DROP CONSTRAINT alert_rules_asks_for_something,
    DROP COLUMN watch_levels, DROP COLUMN watch_setups, DROP COLUMN watch_ideas,
    ADD CONSTRAINT alert_rules_check CHECK (bullish OR bearish);
DROP FUNCTION watch_tenants();
DROP TABLE watch_entries, watch_items;
