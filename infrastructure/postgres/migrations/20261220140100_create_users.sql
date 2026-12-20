-- +goose Up
CREATE TABLE users (
    id             uuid PRIMARY KEY,
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    email          text NOT NULL UNIQUE CHECK (email = lower(email) AND length(email) BETWEEN 3 AND 254),
    password_hash  text,
    google_subject text UNIQUE CHECK (length(google_subject) BETWEEN 1 AND 255),
    role           text NOT NULL CHECK (role IN ('owner', 'member')),
    platform_admin boolean NOT NULL DEFAULT false,
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (password_hash IS NOT NULL OR google_subject IS NOT NULL)
);

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON users TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
CREATE POLICY admin_read ON users FOR SELECT TO b3core_admin USING (true);

-- The app cannot change a role or touch the platform_admin flag.
GRANT SELECT, INSERT (id, tenant_id, email, password_hash, google_subject, role, created_at),
    UPDATE (password_hash, google_subject) ON users TO b3core_app;
GRANT INSERT (platform_admin), UPDATE (platform_admin, role) ON users TO b3core_admin;

-- +goose Down
DROP TABLE users;
