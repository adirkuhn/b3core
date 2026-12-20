-- +goose Up
CREATE TABLE system_configs (
    key        text PRIMARY KEY CHECK (key ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$'),
    -- Platform settings belong to the system tenant.
    tenant_id  uuid NOT NULL REFERENCES tenants (id) CHECK (tenant_id = '00000000-0000-0000-0000-000000000001'),
    value      jsonb,
    secret     bytea,
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- A setting is either readable or encrypted.
    CHECK ((value IS NULL) <> (secret IS NULL))
);

ALTER TABLE system_configs ENABLE ROW LEVEL SECURITY;
ALTER TABLE system_configs FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON system_configs TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

GRANT SELECT ON system_configs TO b3core_app;
GRANT INSERT, UPDATE (value, secret, updated_at), DELETE ON system_configs TO b3core_admin;

-- +goose Down
DROP TABLE system_configs;
