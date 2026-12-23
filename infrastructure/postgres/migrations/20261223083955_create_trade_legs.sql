-- The legs of a trade, in the units and at the prices that were traded.
-- Prices are in ten-thousandths of a real and never negative: the side tells
-- whether they were paid or received. Trades entered before keep only their
-- net price. A dust leg expired worthless ("virou pó") and has a price of 0.

-- +goose Up
-- A leg names the tenant of its trade, so that it cannot belong to another.
ALTER TABLE trades ADD CONSTRAINT trades_tenant_id UNIQUE (tenant_id, id);

CREATE TABLE trade_legs (
    tenant_id   uuid NOT NULL,
    trade_id    uuid NOT NULL,
    position    smallint NOT NULL CHECK (position BETWEEN 1 AND 8),
    side        text NOT NULL CHECK (side IN ('buy', 'sell')),
    instrument  text NOT NULL CHECK (instrument IN ('stock', 'call', 'put')),
    ticker      text NOT NULL CHECK (ticker ~ '^[A-Z0-9]{4,12}$'),
    strike      double precision NOT NULL DEFAULT 0,
    expiry      date NOT NULL,
    quantity    bigint NOT NULL CHECK (quantity BETWEEN 1 AND 100000000),
    entry_price bigint NOT NULL CHECK (entry_price BETWEEN 0 AND 10000000000),
    exit_price  bigint CHECK (exit_price BETWEEN 0 AND 10000000000),
    exit_day    date,
    dust        boolean NOT NULL DEFAULT false,
    PRIMARY KEY (trade_id, position),
    FOREIGN KEY (tenant_id, trade_id) REFERENCES trades (tenant_id, id) ON DELETE CASCADE,
    CHECK (num_nulls(exit_price, exit_day) IN (0, 2)),
    CHECK (NOT dust OR exit_price = 0)
);

ALTER TABLE trade_legs ENABLE ROW LEVEL SECURITY;
ALTER TABLE trade_legs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON trade_legs TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE (quantity, entry_price, exit_price, exit_day, dust) ON trade_legs TO b3core_app;

-- An open trade can be corrected and a closed one reopened.
GRANT UPDATE (quantity, entry_price, opened_on, notes) ON trades TO b3core_app;

-- +goose Down
REVOKE UPDATE (quantity, entry_price, opened_on, notes) ON trades FROM b3core_app;
DROP TABLE trade_legs;
ALTER TABLE trades DROP CONSTRAINT trades_tenant_id;
