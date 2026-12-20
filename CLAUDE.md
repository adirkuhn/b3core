# b3core

Multi-tenant platform for analysing B3 (Brazilian exchange) equities and options: data ingestion, option pricing, strategy suggestions, trade journal, public API and admin observability console.

`requirements.md` is the full specification. Read the relevant section before designing a feature. Detailed rules live in `.claude/rules/` and load when matching files are touched.

**Status:** specification only, no code yet. Next is Phase 1 (section 7 of the spec). Add build, test and lint commands here once they exist.

## Workflow (mandatory)

1. **Investigate first.**
   - Bug: find the root cause, then present the bug, the solution and why it fixes the issue.
   - Feature: present the OpenAPI contracts, domain events, RLS policies and acceptance criteria.
2. **Wait for the user's input** before writing production code.
3. **TDD:** write a failing test, see it fail for the expected reason, make it pass, refactor.
4. **AppSec gate:** run the `appsec-review` skill at the end of every feature.

## Stack

- Backend: Go, Gin, GORM, Goose migrations, NATS JetStream
- Database: PostgreSQL 16+ with forced row-level security
- Frontend: SvelteKit, TypeScript, TradingView Lightweight Charts
- Integration tests: Testcontainers (PostgreSQL, NATS)

## Architecture

Dependencies point inward: `infrastructure → application → domain`.

| Layer | Contains | Must not import |
|---|---|---|
| `domain/` | Entities, value objects, events, ports | `application/`, `infrastructure/`, `internal/` |
| `application/` | Use cases (one per file), DTOs, service interfaces | `infrastructure/` |
| `infrastructure/` | Repositories, HTTP handlers, NATS, external clients | |
| `internal/` | Config, tenant, txctx, eventrecord | |

- Every state change records a domain event in the same transaction, through the outbox.
- Every HTTP endpoint has a validated request and response contract in OpenAPI 3.1.
- Every entity and event has a canonical URI (`urn:b3lab:...`) and a REST URL.
- Runtime configuration belongs in the database through the Admin Console. The only environment variables are `DB_DSN`, `GOOSE_DBSTRING`, `NATS_URL` and `MASTER_KEY`.

## Open decisions

Ask the user before building on any of these. Remove each one when it is settled.

- **Outbox relay access:** it must read events of all tenants, but the app role is restricted by RLS. Needs its own role or policy.
- **super_admin access:** the spec uses a `bypass_rls` setting that the app role could set itself. A separate database role is the proposed alternative.
- **Sessions:** the spec mentions both session cookies and JWT. Opaque server-side sessions are proposed.
- **Setup wizard:** needs protection so the first visitor cannot claim the admin account. A one-time token in the server log is proposed.
- **B3 data licensing:** check redistribution rights before exposing quotes through the public API.

## Public repository

Never commit secrets, real user data, `.env` files or downloaded B3 data files. Use small synthetic fixtures in tests.
