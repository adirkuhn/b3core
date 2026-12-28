-- What a platform admin chose for each strategy of the engine: on or off and
-- the parameters set apart from their defaults. One configuration for the
-- whole platform, owned by the system tenant like the settings.

-- +goose Up
CREATE TABLE strategy_configs (
    structure  text PRIMARY KEY CHECK (structure ~ '^[a-z][a-z0-9_]{0,63}$'),
    tenant_id  uuid NOT NULL REFERENCES tenants (id) CHECK (tenant_id = '00000000-0000-0000-0000-000000000001'),
    enabled    boolean NOT NULL,
    parameters jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(parameters) = 'object'),
    updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE strategy_configs ENABLE ROW LEVEL SECURITY;
ALTER TABLE strategy_configs FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON strategy_configs TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
CREATE POLICY ingest_read ON strategy_configs FOR SELECT TO b3core_ingest USING (true);

GRANT SELECT ON strategy_configs TO b3core_app, b3core_ingest;
GRANT INSERT, UPDATE (enabled, parameters, updated_at), DELETE ON strategy_configs TO b3core_admin;

-- +goose Down
DROP TABLE strategy_configs;
