package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestFundamentalsKeepTheNewestFiling(t *testing.T) {
	fillMarket(t, 30) // ABCD4 trades
	admin := pgtest.ConnectAsAdmin(t)
	exec(t, admin, "TRUNCATE companies, company_tickers, company_flows, company_balances, company_capital, company_releases, cvm_archives CASCADE")
	const cnpj = "11.111.111/0001-11"
	filed := func(y int, version int) fundamentals.Filing {
		return fundamentals.Filing{CVMCode: "009999", FiledFor: calendar.Date(y, 12, 31), Version: version}
	}
	year := func(y int, income fundamentals.Money, filing fundamentals.Filing) fundamentals.Filed[fundamentals.Flow] {
		return fundamentals.Filed[fundamentals.Flow]{Filing: filing, Value: fundamentals.Flow{CNPJ: cnpj, Start: calendar.Date(y, 1, 1),
			End: calendar.Date(y, 12, 31), Basis: fundamentals.Consolidated, Revenue: 10 * income, EBIT: 2 * income, NetIncome: income, ControllerIncome: income,
			DandA: -income, InterestOnEquity: income / 2, Dividends: income / 4, EPS: float64(income) / 200, ValueAdded: y == 2025}}
	}
	var repo postgres.FundamentalsRepository
	write := asSystem(t, pgtest.IngestRole)
	write(func(ctx context.Context) error {
		if n, err := repo.SaveRegister(ctx, []fundamentals.Company{{CNPJ: cnpj, CVMCode: "009999", Name: "ABCD S.A.", Sector: "Petróleo e Gás",
			Listings: []fundamentals.Listing{{Ticker: "ABCD3", Class: fundamentals.Ordinary}, {Ticker: "ABCD4", Class: fundamentals.Preferred}}},
			{CNPJ: "not a cnpj", Name: "x"}, {CNPJ: "22.222.222/0001-22", CVMCode: "9A", Name: "bad code"}}); err != nil || n != 1 {
			t.Fatalf("register = %d, %v", n, err)
		}
		// The 2025 filing restates 2024; the same period twice in one archive keeps the newest.
		_, err := repo.SaveStatements(ctx, fundamentals.Statements{
			Flows: []fundamentals.Filed[fundamentals.Flow]{year(2024, 80, filed(2025, 1)), year(2025, 100, filed(2025, 1)), year(2024, 70, filed(2024, 3))},
			Balances: []fundamentals.Filed[fundamentals.Balance]{{Filing: filed(2025, 1), Value: fundamentals.Balance{CNPJ: cnpj,
				Basis: fundamentals.Consolidated, End: calendar.Date(2025, 12, 31), Equity: 1000, Minority: 10, ShortDebt: 50, Cash: 20}}},
			Capital: []fundamentals.Filed[fundamentals.Capital]{{Filing: filed(2025, 1), Value: fundamentals.Capital{CNPJ: cnpj,
				End: calendar.Date(2025, 12, 31), Ordinary: 100, Preferred: 100}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		// A negative count cannot be stored: the row is left out, the rest saved.
		if _, err := repo.SaveStatements(ctx, fundamentals.Statements{Capital: []fundamentals.Filed[fundamentals.Capital]{{Filing: filed(2024, 1),
			Value: fundamentals.Capital{CNPJ: cnpj, End: calendar.Date(2024, 12, 31), Ordinary: -1}}}}); err != nil {
			t.Fatal(err)
		}
		// The individual statements of the same company are kept, but not used
		// next to the consolidated ones.
		solo := year(2025, 999, filed(2025, 1))
		solo.Value.Basis = fundamentals.Individual
		if _, err := repo.SaveStatements(ctx, fundamentals.Statements{Flows: []fundamentals.Filed[fundamentals.Flow]{solo},
			Balances: []fundamentals.Filed[fundamentals.Balance]{{Filing: filed(2025, 1), Value: fundamentals.Balance{CNPJ: cnpj,
				Basis: fundamentals.Individual, End: calendar.Date(2025, 12, 31), Equity: 5}}}}); err != nil {
			t.Fatal(err)
		}
		// The first day a period was received stays: a correction comes later.
		// A day before the end of the period cannot be a release.
		release := func(end, received time.Time) fundamentals.Release {
			return fundamentals.Release{CNPJ: cnpj, PeriodEnd: end, Received: received}
		}
		for _, releases := range [][]fundamentals.Release{
			{release(calendar.Date(2025, 12, 31), calendar.Date(2026, 3, 20)), release(calendar.Date(2025, 9, 30), calendar.Date(2025, 11, 5))},
			{release(calendar.Date(2025, 12, 31), calendar.Date(2026, 2, 25)), release(calendar.Date(2025, 6, 30), calendar.Date(2025, 6, 1))},
			{release(calendar.Date(2025, 12, 31), calendar.Date(2026, 4, 1))},
		} {
			if _, err := repo.SaveStatements(ctx, fundamentals.Statements{Releases: releases}); err != nil {
				t.Fatal(err)
			}
		}
		// An older archive read later does not undo the restatement.
		if _, err := repo.SaveStatements(ctx, fundamentals.Statements{
			Flows: []fundamentals.Filed[fundamentals.Flow]{year(2024, 60, filed(2024, 2))}}); err != nil {
			t.Fatal(err)
		}
		// A header longer than the column is cut, not a failed import.
		if err := repo.SetStamp(ctx, "dfp_cia_aberta_2025", strings.Repeat("x", 300)); err != nil {
			return err
		}
		if err := repo.SetStamp(ctx, "dfp_cia_aberta_2025", "x|1"); err != nil {
			return err
		}
		stamps, err := repo.Stamps(ctx)
		if err != nil || stamps["dfp_cia_aberta_2025"] != "x|1" {
			t.Errorf("stamps = %v, %v", stamps, err)
		}
		return nil
	})

	// The last session of ABCD4 opens at half the close before, with a new
	// distribution: a split of 2 for 1 after the count.
	exec(t, admin, `UPDATE daily_bars SET distribution = 1, open = open / 2
		WHERE ticker = 'ABCD4' AND date = (SELECT max(date) FROM daily_bars WHERE ticker = 'ABCD4')`)
	app := postgres.NewTransactor(openAs(t, pgtest.AppRole))
	screen := appfundamentals.NewScreen(app, repo, postgres.NewSettingsRepository(nil))
	user := seedUser(t).identity()
	detail, err := screen.Company(t.Context(), user, "ABCD4")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Basis != fundamentals.Consolidated || detail.Balance.Equity != 1000 || len(detail.Flows) != 2 || detail.Flows[0].NetIncome != 80 || detail.Flows[1].Dividends != 25 || detail.Flows[1].EPS != 0.5 || !detail.Flows[1].ValueAdded || detail.Flows[0].ValueAdded ||
		detail.Balance.Minority != 10 || len(detail.Capitals) != 1 || detail.Capitals[0].Preferred != 100 || len(detail.Company.Listings) != 2 {
		t.Fatalf("detail = %+v", detail)
	}
	if want := []fundamentals.Release{
		{CNPJ: detail.Company.CNPJ, PeriodEnd: calendar.Date(2025, 9, 30), Received: calendar.Date(2025, 11, 5)},
		{CNPJ: detail.Company.CNPJ, PeriodEnd: calendar.Date(2025, 12, 31), Received: calendar.Date(2026, 2, 25)},
	}; !slices.EqualFunc(detail.Releases, want, func(a, b fundamentals.Release) bool {
		return a.CNPJ == b.CNPJ && a.PeriodEnd.Equal(b.PeriodEnd) && a.Received.Equal(b.Received)
	}) {
		t.Errorf("releases = %+v", detail.Releases)
	}
	if g := detail.Gaps["ABCD4"]; len(g) != 1 || g[0].Before/g[0].After < 1.9 || g[0].Before/g[0].After > 2.1 {
		t.Errorf("gaps = %+v", detail.Gaps)
	}
	// Periods of a company that is not registered are kept but not read.
	write(func(ctx context.Context) error {
		_, err := repo.SaveStatements(ctx, fundamentals.Statements{Flows: []fundamentals.Filed[fundamentals.Flow]{{Filing: filed(2025, 1),
			Value: fundamentals.Flow{CNPJ: "33.333.333/0001-33", Basis: fundamentals.Consolidated, Start: calendar.Date(2025, 1, 1), End: calendar.Date(2025, 12, 31)}}}})
		return err
	})
	var out bytes.Buffer
	logged := postgres.FundamentalsRepository{Log: slog.New(slog.NewJSONHandler(&out, nil))}
	// Every company reads the same gaps: the other ticker has none.
	err = app.WithTenant(t.Context(), user.TenantID, func(ctx context.Context) error {
		all, err := logged.Companies(ctx)
		if err != nil {
			return err
		}
		for _, c := range all {
			if c.Company.CNPJ != detail.Company.CNPJ {
				continue
			}
			if g := c.Gaps["ABCD4"]; len(g) != 1 || !g[0].Date.Equal(detail.Gaps["ABCD4"][0].Date) || len(c.Gaps) != 1 {
				t.Errorf("gaps of every company = %+v", c.Gaps)
			}
			return nil
		}
		t.Error("the company is not among every company")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Each query of the companies is logged with its time and its rows.
	parts := map[string]float64{}
	for line := range bytes.Lines(out.Bytes()) {
		var l struct {
			Msg      string   `json:"msg"`
			Part     string   `json:"part"`
			Rows     *float64 `json:"rows"`
			Duration *float64 `json:"duration_ms"`
		}
		if err := json.Unmarshal(line, &l); err != nil || l.Msg != "screener read" || l.Duration == nil {
			t.Fatalf("line %s: %v", line, err)
		}
		if l.Rows != nil {
			parts[l.Part] = *l.Rows
		} else {
			parts[l.Part] = -1
		}
	}
	flows := float64(count(t, admin, `SELECT count(*) FROM company_flows WHERE cnpj = $1`, cnpj))
	if parts["companies.flows"] != flows || parts["companies.companies"] != 1 || parts["companies.tickers"] != 2 || parts["companies.gaps"] != 1 {
		t.Errorf("parts = %v, want %v flows", parts, flows)
	}
	for _, part := range []string{"companies.balances", "companies.capital", "companies.releases", "companies.assembly"} {
		if _, ok := parts[part]; !ok {
			t.Errorf("%s not logged: %v", part, parts)
		}
	}
	if q, ok := detail.Quotes["ABCD4"]; !ok || q.Close <= 0 {
		t.Errorf("quotes = %+v", detail.Quotes)
	}
	gate := 0.0
	got, err := screen.Execute(t.Context(), appfundamentals.ScreenInput{User: user, MinLiquidity: &gate})
	if err != nil || len(got.Rows) != 1 || got.Rows[0].Ticker != "ABCD4" || got.Rows[0].Evaluation.MarketCap == nil {
		t.Fatalf("screen = %+v, %v", got, err)
	}
}

// A ticker filed twice, by one company or by two, is saved once: one INSERT
// cannot write the same row twice.
func TestRegisterSavesARepeatedTickerOnce(t *testing.T) {
	admin := pgtest.ConnectAsAdmin(t)
	exec(t, admin, "TRUNCATE companies, company_tickers, company_flows, company_balances, company_capital, company_releases, cvm_archives CASCADE")
	var repo postgres.FundamentalsRepository
	write := asSystem(t, pgtest.IngestRole)
	write(func(ctx context.Context) error {
		n, err := repo.SaveRegister(ctx, []fundamentals.Company{
			{CNPJ: "11.111.111/0001-11", CVMCode: "009999", Name: "CRTE S.A.", Listings: []fundamentals.Listing{
				{Ticker: "CRTE3", Class: fundamentals.Ordinary}, {Ticker: "CRTE3", Class: fundamentals.Preferred}}},
			{CNPJ: "22.222.222/0001-22", CVMCode: "008888", Name: "OTHER S.A.", Listings: []fundamentals.Listing{
				{Ticker: "CRTE3", Class: fundamentals.Ordinary}, {Ticker: "OTHR3", Class: fundamentals.Ordinary}}},
		})
		if err != nil || n != 2 {
			t.Fatalf("register = %d, %v", n, err)
		}
		return nil
	})
	var got string
	if err := admin.QueryRow(t.Context(), "SELECT string_agg(ticker || ' ' || cnpj || ' ' || class, ', ' ORDER BY ticker) FROM company_tickers").
		Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "CRTE3 11.111.111/0001-11 " + string(fundamentals.Ordinary) + ", OTHR3 22.222.222/0001-22 " + string(fundamentals.Ordinary); got != want {
		t.Errorf("tickers = %s, want %s", got, want)
	}
}

// The closes of a row come oldest first, the last ones only.
func TestClosesAreTheLastSessionsOldestFirst(t *testing.T) {
	fillMarket(t, 70) // ABCD4 closes at 40, 40.1, 40.2 and on
	var repo postgres.FundamentalsRepository
	read := asSystem(t, pgtest.AppRole)
	read(func(ctx context.Context) error {
		got, err := repo.Closes(ctx, []string{"ABCD4", "NONE3"}, 63)
		if err != nil {
			return err
		}
		c := got["ABCD4"]
		if len(c) != 63 || math.Abs(c[0]-40.7) > 1e-9 || math.Abs(c[62]-46.9) > 1e-9 || len(got["NONE3"]) != 0 {
			t.Errorf("closes = %d %v", len(c), c)
		}
		return nil
	})
}

func TestTheVersionOfTheDataFollowsSessionsAndImports(t *testing.T) {
	fillMarket(t, 3)
	var repo postgres.FundamentalsRepository
	read := asSystem(t, pgtest.AppRole)
	version := func() (v string) {
		read(func(ctx context.Context) (err error) {
			v, err = repo.Version(ctx)
			return err
		})
		return v
	}
	first := version()
	if first == "" || version() != first {
		t.Fatalf("version = %q, then %q", first, version())
	}
	admin := pgtest.ConnectAsAdmin(t)
	exec(t, admin, "INSERT INTO cvm_archives (name, stamp, imported_at) VALUES ('dfp_cia_aberta_2025', 'x', now() + interval '1 day') ON CONFLICT (name) DO UPDATE SET imported_at = excluded.imported_at")
	afterImport := version()
	if afterImport == first {
		t.Errorf("an import kept the version %q", first)
	}
	exec(t, admin, `INSERT INTO daily_bars (ticker, date, open, high, low, close, average, trades, quantity, volume)
		SELECT ticker, date + 1, open, high, low, close, average, trades, quantity, volume FROM daily_bars ORDER BY date DESC LIMIT 1`)
	if version() == afterImport {
		t.Errorf("a new session kept the version %q", afterImport)
	}
	// The app reads the time of an import, not what was imported.
	var stamps bool
	if err := admin.QueryRow(t.Context(), "SELECT has_column_privilege('b3core_app', 'cvm_archives', 'stamp', 'SELECT')").Scan(&stamps); err != nil || stamps {
		t.Errorf("the app reads the stamps of the archives: %v", err)
	}
}
