package postgres_test

import (
	"context"
	"strings"
	"testing"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestFundamentalsKeepTheNewestFiling(t *testing.T) {
	fillMarket(t, 30) // ABCD4 trades
	admin := pgtest.ConnectAsAdmin(t)
	exec(t, admin, "TRUNCATE companies, company_tickers, company_flows, company_balances, company_capital, cvm_archives CASCADE")
	const cnpj = "11.111.111/0001-11"
	filed := func(y int, version int) fundamentals.Filing {
		return fundamentals.Filing{CVMCode: "009999", FiledFor: calendar.Date(y, 12, 31), Version: version}
	}
	year := func(y int, income fundamentals.Money, filing fundamentals.Filing) fundamentals.Filed[fundamentals.Flow] {
		return fundamentals.Filed[fundamentals.Flow]{Filing: filing, Value: fundamentals.Flow{CNPJ: cnpj, Start: calendar.Date(y, 1, 1),
			End: calendar.Date(y, 12, 31), Revenue: 10 * income, EBIT: 2 * income, NetIncome: income, ControllerIncome: income,
			DandA: -income, InterestOnEquity: income / 2, Dividends: income / 4, EPS: 1.5, ValueAdded: y == 2025}}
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
				End: calendar.Date(2025, 12, 31), Equity: 1000, Minority: 10, ShortDebt: 50, Cash: 20}}},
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

	app := postgres.NewTransactor(openAs(t, pgtest.AppRole))
	screen := appfundamentals.NewScreen(app, repo, postgres.NewSettingsRepository(nil))
	user := seedUser(t).identity()
	detail, err := screen.Company(t.Context(), user, "ABCD4")
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Flows) != 2 || detail.Flows[0].NetIncome != 80 || detail.Flows[1].Dividends != 25 || detail.Flows[1].EPS != 1.5 || !detail.Flows[1].ValueAdded || detail.Flows[0].ValueAdded ||
		detail.Balance.Minority != 10 || detail.Capital.Preferred != 100 || len(detail.Company.Listings) != 2 {
		t.Fatalf("detail = %+v", detail)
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
