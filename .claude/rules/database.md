---
paths:
  - "**/*.sql"
  - "**/migrations/**"
  - "**/infrastructure/**/*.go"
  - "**/internal/tenant/**"
  - "**/internal/txctx/**"
---

# Database and multi-tenancy

- Change the schema only through Goose migrations. `AutoMigrate` is forbidden.
- Never edit a migration that has been merged. Add a new one.
- Name migrations with a UTC timestamp, never a sequential number: `goose -dir infrastructure/postgres/migrations create <name> sql`.
- Goose rejects a migration older than the last one applied. If another branch merged first, rename yours to a newer timestamp before merging.
- Tenant-scoped tables have `tenant_id UUID NOT NULL`, an RLS policy, and both `ENABLE` and `FORCE ROW LEVEL SECURITY`.
- The application role is `NOSUPERUSER NOBYPASSRLS`. Only migrations use the privileged role.
- Every read and write runs inside `tenant.WithTenant`. Repositories take the transaction from `txctx.FromContext(ctx)` and return an error if it is missing.
- Use bound parameters for values. Check dynamic identifiers and sort columns against an allowlist.

## PostgreSQL pitfalls in the spec's wording

- `SET LOCAL x = ?` fails because `SET` takes no bind parameters. Use `SELECT set_config('app.current_tenant', $1, true)`.
- After a transaction that used it, the setting can read back as `''` on a pooled connection, and `''::uuid` raises an error. Use `NULLIF(current_setting('app.current_tenant', true), '')::uuid`.
- `NULLIF(..., 'bypass_rls')::uuid` yields NULL, which matches no rows. It does not grant access to all tenants.

Every tenant-scoped table needs an integration test, run as the application role, proving that tenant A cannot read or write tenant B's rows and that a missing tenant returns no rows.
