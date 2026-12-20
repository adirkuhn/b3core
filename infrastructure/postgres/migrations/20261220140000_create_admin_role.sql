-- The admin role has the rights of the app role and can also read the
-- operational data of all tenants. It writes inside one tenant, like the app.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'b3core_admin') THEN
        CREATE ROLE b3core_admin NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
    ELSIF EXISTS (
        SELECT 1 FROM pg_roles
        WHERE rolname = 'b3core_admin' AND (rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole)
    ) THEN
        RAISE EXCEPTION 'role b3core_admin exists with elevated attributes';
    END IF;
END
$$;
-- +goose StatementEnd

GRANT b3core_app TO b3core_admin;

CREATE POLICY admin_read ON tenants FOR SELECT TO b3core_admin USING (true);
CREATE POLICY admin_read ON domain_events FOR SELECT TO b3core_admin USING (true);
CREATE POLICY admin_read ON outbox FOR SELECT TO b3core_admin USING (true);
CREATE POLICY admin_read ON processed_events FOR SELECT TO b3core_admin USING (true);
CREATE POLICY admin_read ON dead_letters FOR SELECT TO b3core_admin USING (true);
GRANT SELECT ON outbox TO b3core_admin;

-- +goose Down
REVOKE SELECT ON outbox FROM b3core_admin;
DROP POLICY admin_read ON dead_letters;
DROP POLICY admin_read ON processed_events;
DROP POLICY admin_read ON outbox;
DROP POLICY admin_read ON domain_events;
DROP POLICY admin_read ON tenants;
