-- The ingest role reads files from the internet, so it gets nothing that belongs
-- to a customer: it writes market data, runs jobs, records events of the system
-- tenant and reads settings that are not secret.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'b3core_ingest') THEN
        CREATE ROLE b3core_ingest NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
    ELSIF EXISTS (
        SELECT 1 FROM pg_roles
        WHERE rolname = 'b3core_ingest' AND (rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole)
    ) THEN
        RAISE EXCEPTION 'role b3core_ingest exists with elevated attributes';
    END IF;
END
$$;
-- +goose StatementEnd

CREATE POLICY ingest_insert ON domain_events FOR INSERT TO b3core_ingest
    WITH CHECK (tenant_id = '00000000-0000-0000-0000-000000000001');
CREATE POLICY ingest_insert ON outbox FOR INSERT TO b3core_ingest
    WITH CHECK (tenant_id = '00000000-0000-0000-0000-000000000001');
CREATE POLICY ingest_read ON system_configs FOR SELECT TO b3core_ingest USING (secret IS NULL);

GRANT INSERT ON domain_events TO b3core_ingest;
GRANT INSERT (event_id, tenant_id) ON outbox TO b3core_ingest;
GRANT SELECT ON system_configs TO b3core_ingest;

-- The role stays, because roles belong to the server and other databases may use it.
-- +goose Down
REVOKE SELECT ON system_configs FROM b3core_ingest;
REVOKE INSERT (event_id, tenant_id) ON outbox FROM b3core_ingest;
REVOKE INSERT ON domain_events FROM b3core_ingest;
DROP POLICY ingest_read ON system_configs;
DROP POLICY ingest_insert ON outbox;
DROP POLICY ingest_insert ON domain_events;
