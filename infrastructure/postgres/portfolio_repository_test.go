package postgres_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	appportfolio "github.com/adirkuhn/b3core/application/portfolio"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/portfolio"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
	"github.com/adirkuhn/b3core/internal/eventrecord"
)

type exportReader portfolio.Export

func (r exportReader) Read([]byte) (portfolio.Export, error) { return portfolio.Export(r), nil }

func trades(lines ...portfolio.Movement) exportReader {
	e := portfolio.Export{Kind: portfolio.Trades}
	for i, m := range lines {
		e.Lines = append(e.Lines, portfolio.Line{Row: i + 2, Movement: m})
	}
	return exportReader(e)
}

func TestPortfolioImportsAddOnlyNewMovements(t *testing.T) {
	user := seedUser(t).identity()
	app := postgres.NewTransactor(openAs(t, pgtest.AppRole))
	deps := appportfolio.Deps{Transactor: app, Store: postgres.PortfolioRepository{}, Recorder: eventrecord.Recorder{},
		Clock: fixedClock{calendar.Date(2026, 12, 23)}}
	origin := events.Origin{ActorURI: identity.URI(user.UserID), CorrelationID: uuid.New()}
	buy := portfolio.Movement{Date: calendar.Date(2026, 1, 5), Ticker: "ABCD4", Kind: portfolio.Buy, Quantity: 100, Price: 100_000}
	sell := portfolio.Movement{Date: calendar.Date(2026, 2, 5), Ticker: "ABCD4", Kind: portfolio.Sell, Quantity: 40, Price: 130_000}
	importing := func(r exportReader, content string) (appportfolio.Imported, error) {
		return appportfolio.NewImportFile(deps, r).Execute(t.Context(),
			appportfolio.ImportInput{User: user, FileName: "negociacao.xlsx", Content: []byte(content), Origin: origin})
	}
	first, err := importing(trades(buy, buy), "first")
	if err != nil || first.Added != 2 {
		t.Fatalf("first = %+v, %v", first, err)
	}
	second, err := importing(trades(buy, buy, sell), "second")
	if err != nil || second.Added != 1 {
		t.Fatalf("second = %+v, %v", second, err)
	}
	if _, err := importing(trades(buy), "first"); !errors.Is(err, portfolio.ErrDuplicateFile) {
		t.Errorf("same file: %v", err)
	}

	browse := appportfolio.NewBrowse(app, postgres.PortfolioRepository{}, postgres.MarketRepository{})
	held, err := browse.Consolidated(t.Context(), user)
	if err != nil || len(held) != 1 || held[0].Quantity != 160 || held[0].Average != 100_000 || held[0].Realised != 1_200_000 {
		t.Fatalf("held = %+v, %v", held, err)
	}
	imports, err := browse.Imports(t.Context(), user, portfolio.Filter{Limit: 10})
	if err != nil || len(imports) != 2 || imports[0].ID != second.ID || imports[0].Added != 1 || imports[0].Rows != 3 {
		t.Fatalf("imports = %+v, %v", imports, err)
	}
	moves, err := browse.Movements(t.Context(), user, "ABCD4", portfolio.Filter{Limit: 2})
	if err != nil || len(moves) != 2 || moves[0].Kind != portfolio.Sell {
		t.Fatalf("movements = %+v, %v", moves, err)
	}

	// Deleting the second import takes its sale away.
	if err := appportfolio.NewDeleteImport(deps).Execute(t.Context(), appportfolio.DeleteImportInput{User: user, ImportID: second.ID, Origin: origin}); err != nil {
		t.Fatal(err)
	}
	if held, _ := browse.Consolidated(t.Context(), user); len(held) != 1 || held[0].Quantity != 200 {
		t.Errorf("after delete = %+v", held)
	}
	err = appportfolio.NewDeleteImport(deps).Execute(t.Context(), appportfolio.DeleteImportInput{User: user, ImportID: second.ID, Origin: origin})
	if !errors.Is(err, portfolio.ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
	other := seedUser(t).identity()
	if err := appportfolio.NewDeleteImport(deps).Execute(t.Context(), appportfolio.DeleteImportInput{User: other, ImportID: first.ID, Origin: origin}); !errors.Is(err, portfolio.ErrNotFound) {
		t.Errorf("delete by another user: %v", err)
	}
	var recorded int
	if err := pgtest.ConnectAsAdmin(t).QueryRow(t.Context(), `SELECT count(*) FROM domain_events WHERE tenant_id = $1 AND type LIKE 'portfolio.import.%'`,
		user.TenantID).Scan(&recorded); err != nil || recorded != 3 {
		t.Errorf("events = %d, %v", recorded, err)
	}
}

func TestPortfolioTablesAreIsolated(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	a, b := seedUser(t), seedUser(t)
	importOf := func(u seededUser) string {
		id := uuid.NewString()
		exec(t, owner, `INSERT INTO portfolio_imports (id, tenant_id, user_id, kind, file_name, hash, rows, skipped)
			VALUES ($1, $2, $3, 'trades', 'x.xlsx', repeat('a', 64), 1, 0)`, id, u.tenant, u.id)
		exec(t, owner, `INSERT INTO portfolio_movements (id, tenant_id, user_id, import_id, key, date, ticker, kind, quantity, price, value)
			VALUES (gen_random_uuid(), $1, $2, $3, repeat('b', 64), '2026-01-05', 'ABCD4', 'buy', 1, 1, 0)`, u.tenant, u.id, id)
		return id
	}
	importOf(a)
	importB := importOf(b)
	app := connectAs(t, pgtest.AppRole)
	for _, table := range []string{"portfolio_imports", "portfolio_movements"} {
		asTenant(t, app, a.tenant, func(tx pgx.Tx) {
			if n := count(t, tx, "SELECT count(*) FROM "+table); n != 1 {
				t.Errorf("%s: visible rows = %d, want only the tenant's own", table, n)
			}
		})
		if n := count(t, app, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("%s without a tenant = %d", table, n)
		}
	}
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		if n := exec(t, tx, "DELETE FROM portfolio_imports WHERE id = $1", importB); n != 0 {
			t.Errorf("imports of the other tenant deleted = %d", n)
		}
	})
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		_, err := tx.Exec(t.Context(), `INSERT INTO portfolio_imports (id, tenant_id, user_id, kind, file_name, hash, rows, skipped)
			VALUES (gen_random_uuid(), $1, $2, 'trades', 'x.xlsx', repeat('c', 64), 1, 0)`, b.tenant, b.id)
		assertCode(t, err, insufficientPrivilege)
	})
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		// A movement cannot hang on the import of another tenant.
		_, err := tx.Exec(t.Context(), `INSERT INTO portfolio_movements (id, tenant_id, user_id, import_id, key, date, ticker, kind, quantity, price, value)
			VALUES (gen_random_uuid(), $1, $2, $3, repeat('d', 64), '2026-01-05', 'ABCD4', 'buy', 1, 1, 0)`, a.tenant, a.id, importB)
		assertCode(t, err, "23503")
	})
}
