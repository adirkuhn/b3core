package postgres_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

// PostgreSQL error codes.
const (
	insufficientPrivilege = "42501"
	foreignKeyViolation   = "23503"
	uniqueViolation       = "23505"
)

func TestMain(m *testing.M) {
	os.Exit(pgtest.Run(m))
}

func connectAs(t *testing.T, role string) *pgx.Conn {
	t.Helper()
	return pgtest.Connect(t, pgtest.RoleDSN(t, role))
}

type executor interface {
	Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
}

type querier interface {
	QueryRow(ctx context.Context, query string, args ...any) pgx.Row
}

func exec(t *testing.T, db executor, query string, args ...any) int64 {
	t.Helper()
	tag, err := db.Exec(t.Context(), query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return tag.RowsAffected()
}

func count(t *testing.T, db querier, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Errorf("error = %v, want PostgreSQL code %s", err, code)
	}
}

// asTenant runs fn in a transaction scoped to the tenant, then rolls back.
func asTenant(t *testing.T, conn *pgx.Conn, tenant string, fn func(tx pgx.Tx)) {
	t.Helper()
	tx, err := conn.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	exec(t, tx, "SELECT set_config('app.current_tenant', $1, true)", tenant)
	fn(tx)
}

type seeded struct{ tenant, event string }

// seed creates a tenant owning one row in every tenant-scoped table.
func seed(t *testing.T) seeded {
	t.Helper()
	admin := pgtest.ConnectAsAdmin(t)
	var s seeded
	if err := admin.QueryRow(t.Context(),
		"SELECT gen_random_uuid()::text, gen_random_uuid()::text").Scan(&s.tenant, &s.event); err != nil {
		t.Fatal(err)
	}
	exec(t, admin, "INSERT INTO tenants (id, name) VALUES ($1, 'Test tenant')", s.tenant)
	exec(t, admin, insertEvent, s.event, s.tenant)
	exec(t, admin, insertOutbox, s.event, s.tenant)
	exec(t, admin, insertProcessed, s.event, s.tenant)
	exec(t, admin, insertDeadLetter, s.event, s.tenant)
	return s
}

// Every statement takes the event ID and then the tenant ID.
const (
	insertEvent = `INSERT INTO domain_events
		(event_id, tenant_id, type, schema_version, entity_uri, actor_uri, correlation_id, occurred_at, payload)
		VALUES ($1, $2, 'tenancy.tenant.created', 1, 'urn:b3lab:tenant:x', 'urn:b3lab:system', gen_random_uuid(), now(), '{}')`
	insertOutbox     = `INSERT INTO outbox (event_id, tenant_id) VALUES ($1, $2)`
	insertProcessed  = `INSERT INTO processed_events (consumer, event_id, tenant_id) VALUES ('test', $1, $2)`
	insertDeadLetter = `INSERT INTO dead_letters (id, event_id, tenant_id, source, consumer, reason, attempts)
		VALUES (gen_random_uuid(), $1, $2, 'consumer', 'test', 'failed', 5)`
)
