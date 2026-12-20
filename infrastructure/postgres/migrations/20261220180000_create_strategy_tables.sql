-- +goose Up
-- Scenarios are computed from market data, so they have no tenant either.
CREATE TABLE strategy_scenarios (
    underlying text NOT NULL REFERENCES assets (ticker),
    date       date NOT NULL,
    structure  text NOT NULL,
    regime     text NOT NULL,
    iv_bracket text NOT NULL,
    season     text NOT NULL,
    expiry     date NOT NULL CHECK (expiry > date),
    legs       jsonb NOT NULL,
    settled    boolean NOT NULL DEFAULT false,
    -- Per unit. Absent when a corporate action makes the result meaningless.
    profit     double precision CHECK (settled OR profit IS NULL),
    PRIMARY KEY (underlying, date, structure)
);
CREATE INDEX strategy_scenarios_date ON strategy_scenarios (date);
CREATE INDEX strategy_scenarios_open ON strategy_scenarios (expiry) WHERE NOT settled;
CREATE INDEX strategy_scenarios_situation ON strategy_scenarios (structure, regime, iv_bracket) WHERE profit IS NOT NULL;

GRANT SELECT ON strategy_scenarios TO b3core_app;
GRANT SELECT, INSERT, UPDATE (settled, profit) ON strategy_scenarios TO b3core_ingest;

CREATE TABLE suggestions (
    id               uuid PRIMARY KEY,
    tenant_id        uuid NOT NULL,
    user_id          uuid NOT NULL,
    underlying       text NOT NULL REFERENCES assets (ticker),
    date             date NOT NULL,
    structure        text NOT NULL,
    regime           text NOT NULL,
    iv_bracket       text NOT NULL,
    season           text NOT NULL,
    expiry           date NOT NULL,
    legs             jsonb NOT NULL,
    levels           jsonb NOT NULL,
    prob_chart       double precision NOT NULL CHECK (prob_chart BETWEEN 0 AND 1),
    prob_theoretical double precision NOT NULL CHECK (prob_theoretical BETWEEN 0 AND 1),
    -- The basis of prob_historical. All three are absent without enough cases.
    history_wins     integer,
    history_cases    integer CHECK (history_cases >= history_wins),
    history_scope    text,
    status           text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'executed', 'ignored')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, underlying, date, structure),
    UNIQUE (tenant_id, user_id, id),
    CHECK (num_nulls(history_wins, history_cases, history_scope) IN (0, 3)),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX suggestions_user ON suggestions (tenant_id, user_id, id DESC);

ALTER TABLE suggestions ENABLE ROW LEVEL SECURITY;
ALTER TABLE suggestions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON suggestions TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE (status) ON suggestions TO b3core_app;

-- Prices are net per unit, so they are negative when money was received.
CREATE TABLE trades (
    id            uuid PRIMARY KEY,
    tenant_id     uuid NOT NULL,
    user_id       uuid NOT NULL,
    suggestion_id uuid NOT NULL UNIQUE,
    quantity      bigint NOT NULL CHECK (quantity > 0),
    entry_price   double precision NOT NULL,
    opened_on     date NOT NULL,
    exit_price    double precision,
    closed_on     date CHECK (closed_on >= opened_on),
    exit_reason   text CHECK (exit_reason IN ('target', 'stop', 'expiry', 'manual')),
    notes         text NOT NULL DEFAULT '' CHECK (length(notes) <= 1000),
    created_at    timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nulls(exit_price, closed_on, exit_reason) IN (0, 3)),
    FOREIGN KEY (tenant_id, user_id, suggestion_id) REFERENCES suggestions (tenant_id, user_id, id) ON DELETE CASCADE
);
CREATE INDEX trades_user ON trades (tenant_id, user_id, id DESC);

ALTER TABLE trades ENABLE ROW LEVEL SECURITY;
ALTER TABLE trades FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON trades TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE (exit_price, closed_on, exit_reason) ON trades TO b3core_app;

-- +goose Down
DROP TABLE trades, suggestions, strategy_scenarios;
