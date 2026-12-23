-- The files that users import from the investor area of B3 and the movements
-- read from them. Prices and amounts are in ten-thousandths of a real. A
-- movement has a key that is the same in every file that has it, so that
-- files that overlap add only what is new.

-- +goose Up
CREATE TABLE portfolio_imports (
    id         uuid PRIMARY KEY,
    tenant_id  uuid NOT NULL,
    user_id    uuid NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('trades', 'movements')),
    file_name  text NOT NULL CHECK (length(file_name) BETWEEN 1 AND 255),
    hash       text NOT NULL CHECK (hash ~ '^[0-9a-f]{64}$'),
    rows       integer NOT NULL CHECK (rows >= 0),
    added      integer NOT NULL DEFAULT 0 CHECK (added >= 0),
    skipped    integer NOT NULL CHECK (skipped >= 0),
    first_day  date,
    last_day   date CHECK (last_day >= first_day),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT portfolio_imports_hash UNIQUE (tenant_id, user_id, hash),
    UNIQUE (tenant_id, user_id, id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX portfolio_imports_user ON portfolio_imports (tenant_id, user_id, id DESC);

CREATE TABLE portfolio_movements (
    id        uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    user_id   uuid NOT NULL,
    import_id uuid NOT NULL,
    key       text NOT NULL CHECK (key ~ '^[0-9a-f]{64}$'),
    date      date NOT NULL,
    ticker    text NOT NULL CHECK (ticker ~ '^[A-Z0-9]{4}[0-9]{1,2}$'),
    kind      text NOT NULL CHECK (kind IN ('buy', 'sell', 'split', 'reverse_split', 'bonus', 'dividend', 'interest_on_equity', 'income')),
    quantity  bigint NOT NULL CHECK (quantity >= 0),
    price     bigint NOT NULL CHECK (price >= 0),
    value     bigint NOT NULL CHECK (value >= 0),
    UNIQUE (tenant_id, user_id, key),
    FOREIGN KEY (tenant_id, user_id, import_id) REFERENCES portfolio_imports (tenant_id, user_id, id) ON DELETE CASCADE
);
CREATE INDEX portfolio_movements_ticker ON portfolio_movements (tenant_id, user_id, ticker, id DESC);
CREATE INDEX portfolio_movements_import ON portfolio_movements (import_id);

ALTER TABLE portfolio_imports ENABLE ROW LEVEL SECURITY;
ALTER TABLE portfolio_imports FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON portfolio_imports TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
ALTER TABLE portfolio_movements ENABLE ROW LEVEL SECURITY;
ALTER TABLE portfolio_movements FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON portfolio_movements TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

GRANT SELECT, INSERT, DELETE, UPDATE (added) ON portfolio_imports TO b3core_app;
GRANT SELECT, INSERT, DELETE ON portfolio_movements TO b3core_app;

-- +goose Down
DROP TABLE portfolio_movements, portfolio_imports;
