-- The strategies a platform admin builds from leg templates. One list for the
-- whole platform, owned by the system tenant like the settings. The key names
-- the strategy in the ideas, the scenarios and the watchlist.

-- +goose Up
CREATE TABLE custom_strategies (
    id          uuid PRIMARY KEY,
    tenant_id   uuid NOT NULL REFERENCES tenants (id) CHECK (tenant_id = '00000000-0000-0000-0000-000000000001'),
    key         text NOT NULL UNIQUE CHECK (key ~ '^custom_[a-z]{8}$'),
    name        text NOT NULL CHECK (char_length(name) BETWEEN 3 AND 60),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
    enabled     boolean NOT NULL,
    template    jsonb NOT NULL CHECK (jsonb_typeof(template) = 'object' AND pg_column_size(template) <= 16384),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE custom_strategies ENABLE ROW LEVEL SECURITY;
ALTER TABLE custom_strategies FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON custom_strategies TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
CREATE POLICY ingest_read ON custom_strategies FOR SELECT TO b3core_ingest USING (true);

GRANT SELECT ON custom_strategies TO b3core_app, b3core_ingest;
GRANT INSERT, UPDATE (name, description, enabled, template, updated_at), DELETE ON custom_strategies TO b3core_admin;

-- +goose Down
DROP TABLE custom_strategies;
