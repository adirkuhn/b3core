-- +goose Up
CREATE TABLE domain_events (
    event_id       uuid PRIMARY KEY,
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    type           text NOT NULL CHECK (type ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
    schema_version integer NOT NULL CHECK (schema_version > 0),
    entity_uri     text NOT NULL CHECK (entity_uri LIKE 'urn:b3lab:%'),
    actor_uri      text NOT NULL CHECK (actor_uri LIKE 'urn:b3lab:%'),
    correlation_id uuid NOT NULL,
    causation_id   uuid,
    occurred_at    timestamptz NOT NULL,
    payload        jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    -- Lets other tables reference an event together with its tenant.
    UNIQUE (tenant_id, event_id)
);

ALTER TABLE domain_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE domain_events FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON domain_events TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

CREATE POLICY relay_read ON domain_events FOR SELECT TO b3core_relay USING (true);

-- Nobody gets UPDATE or DELETE: the history is append-only.
GRANT SELECT, INSERT ON domain_events TO b3core_app;
GRANT SELECT ON domain_events TO b3core_relay;

-- +goose Down
DROP TABLE domain_events;
