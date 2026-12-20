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

// lastBeforeCompactOptions is the version before option prices moved to
// options and option_prices.
const lastBeforeCompactOptions = 20261220190000

func TestOptionQuotesMoveToCompactTables(t *testing.T) {
	dsn := pgtest.CreateDatabase(t, "compact_options")
	provider, db, err := pgtest.NewMigrator(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := provider.UpTo(t.Context(), lastBeforeCompactOptions); err != nil {
		t.Fatalf("up to %d: %v", lastBeforeCompactOptions, err)
	}
	conn := pgtest.Connect(t, dsn)
	exec(t, conn, `INSERT INTO assets (ticker, isin, name, class, kind) VALUES ('ABCD3', 'BRABCD', 'ABCD', 'ON', 'stock')`)
	exec(t, conn, `INSERT INTO daily_bars (ticker, date, open, high, low, close, average, trades, quantity, volume, distribution)
		VALUES ('ABCD3', '2026-12-17', 1, 1, 1, 10, 1, 1, 1, 1, 0), ('ABCD3', '2026-12-18', 1, 1, 1, 11, 1, 1, 1, 1, 0)`)
	exec(t, conn, `INSERT INTO risk_free_rates (date, selic) VALUES ('2026-12-16', 0.1365)`)
	exec(t, conn, `INSERT INTO option_quotes (ticker, expiry, date, underlying, kind, style, strike, open, high, low, close, bid, ask,
			trades, quantity, volume, spot, volatility, delta, gamma, theta, vega) VALUES
		('ABCDA110', '2027-01-15', '2026-12-17', 'ABCD3', 'call', 'european', 10.25, 0.0143, 336170.5, 0.0001, 0.0142, NULL, 0.0151,
			3, 100, 1462332801.37, 10, 0.3, 0.5, 0.1, -0.01, 0.02),
		('ABCDA110', '2027-01-15', '2026-12-18', 'ABCD3', 'call', 'american', 11, 1, 2, 0.5, 1.5, 1.4, NULL,
			4, 200, 150, 11, NULL, NULL, NULL, NULL, NULL)`)

	if _, err := provider.UpByOne(t.Context()); err != nil {
		t.Fatalf("up: %v", err)
	}
	const moved = `SELECT count(*) FROM option_quotes WHERE ticker = 'ABCDA110' AND expiry = '2027-01-15' AND underlying = 'ABCD3'
		AND kind = 'call' AND style = 'american' AND (
			date = '2026-12-17' AND strike = 10.25 AND open = 0.0143 AND high = 336170.5 AND low = 0.0001 AND close = 0.0142
				AND bid IS NULL AND ask = 0.0151 AND trades = 3 AND quantity = 100 AND volume = 1462332801.37 AND spot = 10
				AND volatility = 0.3 AND selic = 0.1365
			OR date = '2026-12-18' AND strike = 11 AND open = 1 AND high = 2 AND low = 0.5 AND close = 1.5 AND bid = 1.4
				AND ask IS NULL AND trades = 4 AND quantity = 200 AND volume = 150 AND spot = 11 AND volatility IS NULL AND selic = 0.1365)`
	if n := count(t, conn, moved); n != 2 {
		t.Errorf("%d of 2 rows moved exactly", n)
	}
	if n := count(t, conn, "SELECT count(*) FROM options"); n != 1 {
		t.Errorf("options = %d, want 1", n)
	}

	if _, err := provider.Down(t.Context()); err != nil {
		t.Fatalf("down: %v", err)
	}
	// The Greeks are gone, so going back keeps only what the old code reads.
	if n := count(t, conn, "SELECT count(*) FROM option_quotes WHERE strike IN (10.25, 11) AND volatility IS NULL AND delta IS NULL"); n != 2 {
		t.Errorf("%d of 2 rows moved back", n)
	}
}
