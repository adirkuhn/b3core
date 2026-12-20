// Package pgtest runs integration tests against a migrated PostgreSQL
// container. Only tests may import it.
package pgtest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/adirkuhn/b3core/infrastructure/postgres/migrations"
)

// Database roles created by the migrations.
const (
	AppRole    = "b3core_app"
	RelayRole  = "b3core_relay"
	AdminRole  = "b3core_admin"
	IngestRole = "b3core_ingest"
)

var adminDSN string

// Suite is a set of tests, such as *testing.M.
type Suite interface {
	Run() int
}

// Run starts a container, applies the migrations and runs the tests of one
// package. Call it from TestMain and exit with its result.
func Run(m Suite) int {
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
	if err := MigrateUp(ctx, adminDSN); err != nil {
		log.Printf("migrate: %v", err)
		return 1
	}
	return m.Run()
}

// NewMigrator returns a Goose provider and the connection it uses, which the
// caller must close.
func NewMigrator(dsn string) (*goose.Provider, *sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, nil, err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		return nil, nil, errors.Join(err, db.Close())
	}
	return provider, db, nil
}

// MigrateUp applies every migration to a database.
func MigrateUp(ctx context.Context, dsn string) error {
	provider, db, err := NewMigrator(dsn)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return errors.Join(err, db.Close())
}

// ConnectAsAdmin connects as the superuser, which bypasses RLS.
func ConnectAsAdmin(t *testing.T) *pgx.Conn {
	t.Helper()
	return Connect(t, adminDSN)
}

// Connect opens a connection that closes when the test ends.
func Connect(t *testing.T, dsn string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// RoleDSN returns a connection string for a role. Migrations create roles
// without a login, so this enables one, as a deployment would.
func RoleDSN(t *testing.T, role string) string {
	t.Helper()
	const password = "test-only"
	query := fmt.Sprintf("ALTER ROLE %s LOGIN PASSWORD '%s'", pgx.Identifier{role}.Sanitize(), password)
	if _, err := ConnectAsAdmin(t).Exec(t.Context(), query); err != nil {
		t.Fatalf("enable login: %v", err)
	}
	dsn := parseAdminDSN(t)
	dsn.User = url.UserPassword(role, password)
	return dsn.String()
}

// CreateDatabase adds an empty database and returns its admin connection string.
func CreateDatabase(t *testing.T, name string) string {
	t.Helper()
	query := "CREATE DATABASE " + pgx.Identifier{name}.Sanitize()
	if _, err := ConnectAsAdmin(t).Exec(t.Context(), query); err != nil {
		t.Fatalf("create database: %v", err)
	}
	dsn := parseAdminDSN(t)
	dsn.Path = "/" + name
	return dsn.String()
}

func parseAdminDSN(t *testing.T) *url.URL {
	t.Helper()
	dsn, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	return dsn
}
