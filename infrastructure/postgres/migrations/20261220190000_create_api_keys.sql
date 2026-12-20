-- +goose Up
CREATE TABLE api_keys (
    id           uuid PRIMARY KEY,
    tenant_id    uuid NOT NULL,
    user_id      uuid NOT NULL,
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    hint         text NOT NULL CHECK (length(hint) <= 12),
    -- SHA-256 of the token. The token itself is never stored.
    token_hash   bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    access       text NOT NULL CHECK (access IN ('read', 'write')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL CHECK (expires_at > created_at),
    last_used_at timestamptz,
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX api_keys_user ON api_keys (tenant_id, user_id, id DESC);

ALTER TABLE api_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE api_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON api_keys TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE (last_used_at), DELETE ON api_keys TO b3core_app;

-- A request with a key has no tenant yet. See find_session.
-- +goose StatementBegin
CREATE FUNCTION find_api_key(wanted bytea)
RETURNS TABLE (key_id uuid, access text, last_used_at timestamptz, user_id uuid, tenant_id uuid, email text, role text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp
AS $$
    SELECT k.id, k.access, k.last_used_at, u.id, u.tenant_id, u.email, u.role
    FROM public.api_keys k
    JOIN public.users u ON u.tenant_id = k.tenant_id AND u.id = k.user_id
    WHERE k.token_hash = wanted AND k.expires_at > now()
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION find_api_key(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION find_api_key(bytea) TO b3core_app;

-- Owners and platform admins stay, whatever the application does.
CREATE POLICY only_members_are_removed ON users AS RESTRICTIVE FOR DELETE TO b3core_app
    USING (role = 'member' AND NOT platform_admin);
GRANT DELETE ON users TO b3core_app;

-- +goose Down
REVOKE DELETE ON users FROM b3core_app;
DROP POLICY only_members_are_removed ON users;
DROP FUNCTION find_api_key(bytea);
DROP TABLE api_keys;
