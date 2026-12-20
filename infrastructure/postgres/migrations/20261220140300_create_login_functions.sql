-- A login has no tenant yet, so RLS would hide every user. These functions run
-- as their owner and return only what a login needs, for one exact match.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION find_login_by_email(wanted text)
RETURNS TABLE (user_id uuid, tenant_id uuid, password_hash text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp
AS $$
    SELECT u.id, u.tenant_id, u.password_hash FROM public.users u WHERE u.email = wanted
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION find_login_by_google(wanted text)
RETURNS TABLE (user_id uuid, tenant_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp
AS $$
    SELECT u.id, u.tenant_id FROM public.users u WHERE u.google_subject = wanted
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION find_session(wanted bytea)
RETURNS TABLE (user_id uuid, tenant_id uuid, email text, role text, platform_admin boolean, last_seen_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp
AS $$
    SELECT u.id, u.tenant_id, u.email, u.role, u.platform_admin, s.last_seen_at
    FROM public.sessions s
    JOIN public.users u ON u.tenant_id = s.tenant_id AND u.id = s.user_id
    WHERE s.token_hash = wanted
      AND s.expires_at > now()
      AND s.last_seen_at > now() - interval '12 hours'
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION find_login_by_email(text), find_login_by_google(text), find_session(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION find_login_by_email(text), find_login_by_google(text), find_session(bytea) TO b3core_app;

-- +goose Down
DROP FUNCTION find_session(bytea);
DROP FUNCTION find_login_by_google(text);
DROP FUNCTION find_login_by_email(text);
