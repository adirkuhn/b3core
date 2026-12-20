package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

const (
	appRole   = "b3core_app"
	relayRole = "b3core_relay"

	// PostgreSQL error codes.
	insufficientPrivilege = "42501"
	foreignKeyViolation   = "23503"
	uniqueViolation       = "23505"
)

// adminDSN connects as the superuser of the shared test container.
var adminDSN string

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:16-alpine", tcpostgres.BasicWaitStrategies())
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			log.Printf("terminate container: %v", err)
		}
	}()
	if err != nil {
		log.Printf("start PostgreSQL (is Docker running?): %v", err)
		return 1
	}
	if adminDSN, err = container.ConnectionString(ctx, "sslmode=disable"); err != nil {
		log.Printf("connection string: %v", err)
		return 1
	}
	if err := migrateUp(ctx, adminDSN); err != nil {
		log.Printf("migrate: %v", err)
		return 1
	}
	return m.Run()
}

func newMigrator(dsn string) (*goose.Provider, *sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, nil, err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("migrations"))
	if err != nil {
		return nil, nil, errors.Join(err, db.Close())
	}
	return provider, db, nil
}

func migrateUp(ctx context.Context, dsn string) error {
	provider, db, err := newMigrator(dsn)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return errors.Join(err, db.Close())
}

// dsnFor changes the user and database of the admin connection string.
func dsnFor(t *testing.T, user *url.Userinfo, database string) string {
	t.Helper()
	dsn, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	if user != nil {
		dsn.User = user
	}
	if database != "" {
		dsn.Path = "/" + database
	}
	return dsn.String()
}

func connect(t *testing.T, dsn string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

func connectAsAdmin(t *testing.T) *pgx.Conn {
	t.Helper()
	return connect(t, adminDSN)
}

// connectAs logs in as a role. Migrations create roles without a login, so the
// test enables one, as a deployment would.
func connectAs(t *testing.T, role string) *pgx.Conn {
	t.Helper()
	const password = "test-only"
	exec(t, connectAsAdmin(t), fmt.Sprintf("ALTER ROLE %s LOGIN PASSWORD '%s'", role, password))
	return connect(t, dsnFor(t, url.UserPassword(role, password), ""))
}

// createDatabase adds an empty database to the shared container.
func createDatabase(t *testing.T, name string) string {
	t.Helper()
	exec(t, connectAsAdmin(t), "CREATE DATABASE "+name)
	return dsnFor(t, nil, name)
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
	admin := connectAsAdmin(t)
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
