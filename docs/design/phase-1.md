# Phase 1 design: foundation, RLS and outbox

Status: approved and built on 2026-12-20.

## Agreed decisions

- **Sessions:** opaque server-side sessions in HttpOnly cookies. JWT validation applies only to Google ID tokens. Built in Phase 2.
- **Database roles:** separate roles for app, relay and admin instead of the spec's `bypass_rls` setting.
- **Setup wizard:** protected by a one-time token printed in the server log. Built in Phase 2.

## Scope

**In:** folder structure, migrations, database roles and RLS, tenant transactions, event recording, outbox relay, idempotent consumers, dead letters, event catalog, health probes.

**Out (Phase 2):** login, sessions, setup wizard, stored configuration, admin endpoints and screens. Event and dead-letter endpoints wait for Phase 2 because they need authentication. Phase 1 builds the use cases they will call.

## Processes

| Process | Purpose | Database role |
|---|---|---|
| `cmd/api` | HTTP API | `b3core_app` |
| `cmd/worker` | Event consumers | `b3core_app` |
| `cmd/relay` | Publishes the outbox to NATS | `b3core_relay` |
| `cmd/eventcatalog` | Generates `docs/events.md` | none |

Each process gets its own `DB_DSN`, so no new environment variable is needed. A `b3core_admin` role and an admin process follow in Phase 2. The API process never holds credentials that can read every tenant.

## HTTP contract

`api/openapi.yaml` defines `GET /healthz`, `GET /readyz` and the shared error body.

## Data model

| Table | Purpose | `b3core_app` | `b3core_relay` |
|---|---|---|---|
| `tenants` | Tenants | select, insert | none |
| `domain_events` | Append-only event history | select, insert | select |
| `outbox` | Delivery state, one row per event | insert | select, update of delivery columns |
| `processed_events` | Consumer deduplication, keyed by `(consumer, event_id)` | select, insert | none |
| `dead_letters` | Failed deliveries | select, insert, update of status columns | select, insert |

- The deduplication key includes the consumer, since several consumers can handle the same event.
- Market data has no tenant. Its events belong to a reserved **system tenant**, which keeps `tenant_id` mandatory everywhere.
- `outbox` references `domain_events` by `(tenant_id, event_id)`, so the two rows cannot belong to different tenants.

### Migrations

Names start with a UTC timestamp (`YYYYMMDDHHMMSS_name.sql`), so parallel branches do not compete for the next number.

1. `20261220130000_create_roles.sql`: roles without login or password. The deployment enables both, outside git.
2. `20261220130100_create_tenants.sql`
3. `20261220130200_create_domain_events.sql`
4. `20261220130300_create_outbox.sql`
5. `20261220130400_create_processed_events.sql`
6. `20261220130500_create_dead_letters.sql`

Each migration enables and forces RLS on the table it creates. This replaces the spec's later `020_app_role_and_force_rls.sql`, so no table ever exists unprotected. The migration role has `BYPASSRLS`, because forced RLS would otherwise block its own data changes.

### RLS policies

```sql
CREATE POLICY tenant_isolation ON domain_events
  TO b3core_app
  USING      (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

CREATE POLICY relay_read ON domain_events
  FOR SELECT TO b3core_relay USING (true);
```

Every tenant-scoped table gets `tenant_isolation`. On `tenants` it compares `id`. The relay gets policies only on the tables listed above. With no tenant set, queries return no rows.

**Limit:** RLS stops queries that forget a tenant filter. It does not contain a fully compromised API process, which could set any tenant itself.

## Events

| Event | Raised when |
|---|---|
| `tenancy.tenant.created` | A tenant is created |
| `observability.dead_letter.retried` | A dead letter is sent again |
| `observability.dead_letter.archived` | A dead letter is closed without retry |

Recording a dead letter raises no event, because a failing event system would then feed itself.

Envelope: `event_id` (UUIDv7), `type`, `uri`, `schema_version`, `tenant_id`, `entity_uri`, `actor_uri`, `correlation_id`, `causation_id`, `occurred_at`, `payload`. Payloads carry identifiers, not personal data.

NATS subject: `b3lab.events.{type}`.

## Delivery

**Relay**

1. Lock a batch of due `pending` rows with `FOR UPDATE SKIP LOCKED`.
2. Publish each with `Nats-Msg-Id` set to the event ID, and wait for the JetStream acknowledgement.
3. Mark it `published`. On failure, increase `attempts` and back off.
4. After 10 attempts, mark it `dead` and add a dead letter.

While NATS is unreachable the relay pauses without using up attempts, so an outage does not turn the whole backlog into dead letters.

**Consumer**

1. Open a transaction for the event's tenant.
2. Insert into `processed_events`. If the row exists, acknowledge and stop.
3. Run the use case in the same transaction, commit, then acknowledge.
4. After 5 failed deliveries, publish to the dead-letter stream and terminate the message. The worker stores that stream in `dead_letters`.

If a consumer crashes on its last delivery, step 4 never runs. JetStream then sends a max-deliveries advisory, which the dead-letter stream also stores, so it survives a worker that is down. The dead letter ID is derived from the consumer, the event and the delivery, so both paths lead to the same single dead letter. A consumer that committed but crashed before acknowledging gets no dead letter.

The pauses between the 5 deliveries add up to about 6 minutes. If PostgreSQL is down for longer, events in flight become dead letters, which can be retried.

**Retry** marks the dead letter and records `observability.dead_letter.retried`. A consumer of that event republishes the original with the message ID `{event_id}:retry:{dead_letter_id}`, which stays the same if that consumer runs twice. Reusing the original ID inside JetStream's deduplication window would silently drop it. Consumers that already succeeded skip the event.

Delivery is at least once and order is not guaranteed. Consumers must not depend on order.

## Acceptance criteria

Each one becomes a failing test first.

**Tenancy**

1. As the app role, tenant A cannot read, insert or update rows of tenant B.
2. With no tenant set, reads return no rows and writes fail. This also holds on a reused pooled connection.
3. A repository called without a transaction in its context returns an error.
4. A test fails if any table with `tenant_id` lacks forced RLS or a policy.
5. The app and relay roles are neither superuser nor `BYPASSRLS`.
6. The app role cannot update or delete `domain_events`.

**Events**

7. A state change and its event commit together or roll back together.
8. A relay crash between publishing and marking causes no duplicate effect.
9. Two relays running together do not publish the same row twice in normal operation.
10. A NATS outage loses no events and creates no dead letters.
11. Delivering an event twice applies its effect once per consumer.
12. A permanently failing event becomes one dead letter, including after a crash on the last delivery.
13. Retrying a dead letter reaches the failed consumer, even inside the deduplication window.

**Quality**

14. A test fails if `docs/events.md` is stale.
15. A test fails if `domain/` or `application/` breaks the import rules.
16. Real responses match `api/openapi.yaml`.
17. The AppSec review has no open Critical or High findings.

## Build order

1. Go module, folder structure, import-rule test, CI.
2. Migrations, roles and RLS tests.
3. `tenant.WithTenant` and `txctx`.
4. `eventrecord`, the create-tenant use case and the event catalog.
5. Relay.
6. Consumers and dead letters.
7. Health probes and contract test.
8. AppSec review.
