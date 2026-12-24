-- The plan of a trade, and the notifications that the open trades lead to
-- after each session: the stop, the target and the point to manage of the
-- plan, the roll of an option sold in the money and the next lot of a mesh of
-- fences. The worker finds the tenants to check through open_trade_tenants,
-- which runs as its owner and returns only ids.

-- +goose Up
-- stop_loss and take_profit are the loss and the gain of the whole trade, in
-- reais. manage_at is a price of the share; manage_from the close it was set
-- at, which tells the side to watch.
ALTER TABLE trades
    ADD COLUMN plan_stop_loss   double precision CHECK (plan_stop_loss > 0 AND plan_stop_loss <= 1e12),
    ADD COLUMN plan_take_profit double precision CHECK (plan_take_profit > 0 AND plan_take_profit <= 1e12),
    ADD COLUMN plan_manage_at   double precision CHECK (plan_manage_at > 0 AND plan_manage_at <= 1e6),
    ADD COLUMN plan_manage_from double precision CHECK (plan_manage_from > 0 AND plan_manage_from <= 1e6),
    ADD COLUMN plan_updated_at  timestamptz,
    ADD CONSTRAINT trades_plan_manage CHECK ((plan_manage_at IS NULL) = (plan_manage_from IS NULL));
GRANT UPDATE (plan_stop_loss, plan_take_profit, plan_manage_at, plan_manage_from, plan_updated_at) ON trades TO b3core_app;

-- +goose StatementBegin
CREATE FUNCTION open_trade_tenants()
RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp
AS $$
    SELECT DISTINCT t.tenant_id FROM public.trades t WHERE t.closed_on IS NULL
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION open_trade_tenants() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION open_trade_tenants() TO b3core_app;

-- What a user hears about the journal.
ALTER TABLE alert_rules
    ADD COLUMN journal boolean NOT NULL DEFAULT true,
    DROP CONSTRAINT alert_rules_asks_for_something,
    ADD CONSTRAINT alert_rules_asks_for_something
        CHECK (bullish OR bearish OR watch_levels OR watch_setups OR watch_ideas OR journal);

ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_check,
    DROP CONSTRAINT notifications_once,
    ADD COLUMN trade_id uuid,
    ADD COLUMN leg      text CHECK (leg ~ '^[A-Z0-9]{4,12}$'),
    ADD COLUMN quantity bigint CHECK (quantity > 0),
    ADD CONSTRAINT notifications_kind_check CHECK (
        kind IN ('detected', 'confirmed') AND setup IS NOT NULL AND direction IS NOT NULL AND mark IS NULL AND structure IS NULL
            AND trade_id IS NULL
        OR kind = 'level_reached' AND mark IS NOT NULL AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL
            AND structure IS NULL AND trade_id IS NULL
        OR kind IN ('idea_new', 'entry_reached') AND structure IS NOT NULL AND cost IS NOT NULL AND expiry IS NOT NULL
            AND (kind = 'idea_new' OR level IS NOT NULL) AND setup IS NULL AND mark IS NULL AND trade_id IS NULL
        OR kind IN ('stop_reached', 'target_reached', 'manage_point') AND trade_id IS NOT NULL AND structure IS NOT NULL
            AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL AND mark IS NULL
        OR kind = 'roll_due' AND trade_id IS NOT NULL AND structure IS NOT NULL AND leg IS NOT NULL AND quantity IS NOT NULL
            AND level IS NOT NULL AND price IS NOT NULL AND expiry IS NOT NULL AND setup IS NULL AND mark IS NULL
        OR kind = 'mesh_step' AND trade_id IS NOT NULL AND structure IS NOT NULL AND direction IS NOT NULL
            AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL AND mark IS NULL),
    ADD CONSTRAINT notifications_once
        UNIQUE NULLS NOT DISTINCT (tenant_id, user_id, kind, ticker, date, setup, direction, mark, structure, trade_id, leg),
    ADD CONSTRAINT notifications_trade FOREIGN KEY (tenant_id, trade_id) REFERENCES trades (tenant_id, id) ON DELETE CASCADE;

-- +goose Down
REVOKE UPDATE (plan_stop_loss, plan_take_profit, plan_manage_at, plan_manage_from, plan_updated_at) ON trades FROM b3core_app;
DELETE FROM notifications WHERE trade_id IS NOT NULL;
ALTER TABLE notifications
    DROP CONSTRAINT notifications_trade,
    DROP CONSTRAINT notifications_once,
    DROP CONSTRAINT notifications_kind_check,
    DROP COLUMN quantity,
    DROP COLUMN leg,
    DROP COLUMN trade_id,
    ADD CONSTRAINT notifications_kind_check CHECK (
        kind IN ('detected', 'confirmed') AND setup IS NOT NULL AND direction IS NOT NULL AND mark IS NULL AND structure IS NULL
        OR kind = 'level_reached' AND mark IS NOT NULL AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL AND structure IS NULL
        OR kind IN ('idea_new', 'entry_reached') AND structure IS NOT NULL AND cost IS NOT NULL AND expiry IS NOT NULL
            AND (kind = 'idea_new' OR level IS NOT NULL) AND setup IS NULL AND mark IS NULL),
    ADD CONSTRAINT notifications_once UNIQUE NULLS NOT DISTINCT (tenant_id, user_id, kind, ticker, date, setup, direction, mark, structure);
DELETE FROM alert_rules WHERE NOT (bullish OR bearish OR watch_levels OR watch_setups OR watch_ideas);
ALTER TABLE alert_rules
    DROP CONSTRAINT alert_rules_asks_for_something,
    DROP COLUMN journal,
    ADD CONSTRAINT alert_rules_asks_for_something CHECK (bullish OR bearish OR watch_levels OR watch_setups OR watch_ideas);
DROP FUNCTION open_trade_tenants();
ALTER TABLE trades
    DROP CONSTRAINT trades_plan_manage,
    DROP COLUMN plan_updated_at,
    DROP COLUMN plan_manage_from,
    DROP COLUMN plan_manage_at,
    DROP COLUMN plan_take_profit,
    DROP COLUMN plan_stop_loss;
