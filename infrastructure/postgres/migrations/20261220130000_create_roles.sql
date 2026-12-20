-- Roles are created without login or password. The deployment enables both, so
-- no credential is stored in this repository.

-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
    role_name text;
BEGIN
    FOREACH role_name IN ARRAY ARRAY['b3core_app', 'b3core_relay'] LOOP
        -- Roles are shared by all databases of a server, so they may exist.
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name) THEN
            EXECUTE format('CREATE ROLE %I NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE', role_name);
        ELSIF EXISTS (
            SELECT 1 FROM pg_roles
            WHERE rolname = role_name AND (rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole)
        ) THEN
            RAISE EXCEPTION 'role % exists with elevated attributes', role_name;
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- The roles stay, because other databases on the server may use them.
SELECT 1;
