package postgres_test

import (
	"io/fs"
	"regexp"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/infrastructure/postgres/migrations"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestMigrationNamesStartWithTimestamp(t *testing.T) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	name := regexp.MustCompile(`^(\d{14})_[a-z0-9_]+\.sql$`)
	for _, entry := range entries {
		match := name.FindStringSubmatch(entry.Name())
		if match == nil {
			t.Errorf("%s: want YYYYMMDDHHMMSS_snake_case.sql", entry.Name())
			continue
		}
		if _, err := time.Parse("20060102150405", match[1]); err != nil {
			t.Errorf("%s: invalid timestamp: %v", entry.Name(), err)
		}
	}
}

func TestMigrationsCanBeRevertedAndReapplied(t *testing.T) {
	dsn := pgtest.CreateDatabase(t, "roundtrip")
	provider, db, err := pgtest.NewMigrator(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("up: %v", err)
	}
	if _, err := provider.DownTo(t.Context(), 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	left := count(t, pgtest.Connect(t, dsn),
		"SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version'")
	if left != 0 {
		t.Errorf("%d tables left after reverting", left)
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("second up: %v", err)
	}
}

func TestMigrationsRejectPrivilegedExistingRole(t *testing.T) {
	admin := pgtest.ConnectAsAdmin(t)
	dsn := pgtest.CreateDatabase(t, "privileged_role")
	exec(t, admin, "ALTER ROLE b3core_app BYPASSRLS")
	defer exec(t, admin, "ALTER ROLE b3core_app NOBYPASSRLS")

	if err := pgtest.MigrateUp(t.Context(), dsn); err == nil {
		t.Error("migrations accepted an app role that bypasses RLS")
	}
}

func TestSystemTenantExists(t *testing.T) {
	n := count(t, pgtest.ConnectAsAdmin(t),
		"SELECT count(*) FROM tenants WHERE id = '00000000-0000-0000-0000-000000000001'")
	if n != 1 {
		t.Errorf("system tenants = %d, want 1", n)
	}
}
