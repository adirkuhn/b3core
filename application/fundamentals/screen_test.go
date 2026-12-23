package fundamentals_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/domain/identity"
)

type settingsStub struct{}

func (settingsStub) All(context.Context) (map[string]string, error) { return map[string]string{}, nil }

type reader struct {
	companies []appfundamentals.CompanyData
	quotes    map[string]appfundamentals.Quote
	sessions  int
}

func (r *reader) Companies(ctx context.Context) ([]appfundamentals.CompanyData, error) {
	if ctx.Value(inTx{}) == nil {
		return nil, errors.New("outside a transaction")
	}
	return r.companies, nil
}

func (r *reader) Company(_ context.Context, ticker string) (appfundamentals.CompanyData, error) {
	for _, c := range r.companies {
		for _, l := range c.Company.Listings {
			if l.Ticker == ticker {
				return c, nil
			}
		}
	}
	return appfundamentals.CompanyData{}, fundamentals.ErrUnknownCompany
}

func (r *reader) Quotes(_ context.Context, sessions int) (map[string]appfundamentals.Quote, error) {
	r.sessions = sessions
	return r.quotes, nil
}

// perShare gives each year the profit per share of a count, so that the
// count can be checked.
func perShare(flows []fundamentals.Flow, shares float64) []fundamentals.Flow {
	for i := range flows {
		flows[i].EPS = float64(flows[i].ControllerIncome) / shares
	}
	return flows
}

func years(income ...fundamentals.Money) []fundamentals.Flow {
	var out []fundamentals.Flow
	for i, v := range income {
		y := 2020 + i
		out = append(out, fundamentals.Flow{Start: calendar.Date(y, 1, 1), End: calendar.Date(y, 12, 31), Revenue: 10 * v,
			NetIncome: v, ControllerIncome: v, EBIT: 2 * v, InterestOnEquity: v / 2, ValueAdded: true})
	}
	return out
}

func company(cnpj, sector string, tickers ...string) fundamentals.Company {
	c := fundamentals.Company{CNPJ: cnpj, Name: cnpj, Sector: sector}
	for i, t := range tickers {
		class := fundamentals.Ordinary
		if i > 0 {
			class = fundamentals.Preferred
		}
		c.Listings = append(c.Listings, fundamentals.Listing{Ticker: t, Class: class})
	}
	return c
}

func TestScreenRanksTheLiquidShares(t *testing.T) {
	end := calendar.Date(2025, 12, 31)
	good := appfundamentals.CompanyData{Company: company("good", "Petróleo e Gás", "GOOD3", "GOOD4"), Flows: perShare(years(50, 60, 70, 80, 90, 100), 100),
		Balance: &fundamentals.Balance{End: end, Equity: 500}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 50, Preferred: 50}}}
	weak := appfundamentals.CompanyData{Company: company("weak", "Bancos", "WEAK3"), Flows: perShare(years(100, 90, 80, 70, 60, 10), 100),
		Balance: &fundamentals.Balance{End: end, Equity: 1000}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 100}}}
	thin := appfundamentals.CompanyData{Company: company("thin", "Bancos", "THIN3"), Flows: perShare(years(1, 1, 1, 1, 1, 1), 10),
		Balance: &fundamentals.Balance{End: end, Equity: 10}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 10}}}
	day := calendar.Date(2026, 12, 22)
	r := &reader{companies: []appfundamentals.CompanyData{weak, good, thin}, quotes: map[string]appfundamentals.Quote{
		"GOOD3": {Close: 8, Day: day, Liquidity: 3e6}, "GOOD4": {Close: 7, Day: day, Liquidity: 9e6},
		"WEAK3": {Close: 9, Day: day, Liquidity: 5e6}, "THIN3": {Close: 1, Day: day, Liquidity: 1e5},
	}}
	uc := appfundamentals.NewScreen(transactor{}, r, settingsStub{})
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	got, err := uc.Execute(context.Background(), appfundamentals.ScreenInput{User: user})
	if err != nil {
		t.Fatal(err)
	}
	if r.sessions != 21 || got.MinLiquidity != 2.5e6 {
		t.Errorf("sessions = %d, min liquidity = %v", r.sessions, got.MinLiquidity)
	}
	// THIN3 trades too little. GOOD ranks before WEAK on every measure.
	if len(got.Rows) != 3 || got.Rows[0].Ticker != "GOOD4" && got.Rows[0].Ticker != "GOOD3" || got.Rows[2].Ticker != "WEAK3" {
		t.Fatalf("rows = %+v", got.Rows)
	}
	g := got.Rows[0]
	// 50 × 8 + 50 × 7 = 750 for a profit of 100: P/L 7.5.
	if *g.Evaluation.MarketCap != 750 || *g.Evaluation.Metrics[fundamentals.PriceEarnings].Value != 7.5 || g.Position != 1 {
		t.Errorf("good = %+v", g)
	}
	if w := got.Rows[2]; w.Evaluation.Metrics[fundamentals.NetMargin].Status != fundamentals.NotApplicable || w.Position != 3 {
		t.Errorf("weak = %+v", w)
	}

	// A sector and a lower gate.
	gate := 0.0
	got, err = uc.Execute(context.Background(), appfundamentals.ScreenInput{User: user, Sector: "Bancos", MinLiquidity: &gate})
	if err != nil || len(got.Rows) != 2 || got.Rows[0].Company.Sector != "Bancos" {
		t.Errorf("banks = %+v, %v", got.Rows, err)
	}
	sectors := got.Sectors
	if len(sectors) != 2 || sectors[0] != "Bancos" || sectors[1] != "Petróleo e Gás" {
		t.Errorf("sectors = %v", sectors)
	}
}

func TestScreenLeavesOutStaleQuotes(t *testing.T) {
	end := calendar.Date(2025, 12, 31)
	c := appfundamentals.CompanyData{Company: company("good", "x", "GOOD3", "OLDY4"), Flows: perShare(years(1, 1, 1, 1, 1, 1), 10),
		Balance: &fundamentals.Balance{End: end, Equity: 5}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 5, Preferred: 5}}}
	r := &reader{companies: []appfundamentals.CompanyData{c}, quotes: map[string]appfundamentals.Quote{
		"GOOD3": {Close: 1, Day: calendar.Date(2026, 12, 22), Liquidity: 3e6},
		"OLDY4": {Close: 1, Day: calendar.Date(2026, 1, 2), Liquidity: 3e6}, // no longer trades
	}}
	got, err := appfundamentals.NewScreen(transactor{}, r, settingsStub{}).Execute(context.Background(),
		appfundamentals.ScreenInput{User: identity.Identity{TenantID: uuid.New()}})
	if err != nil || len(got.Rows) != 1 || got.Rows[0].Ticker != "GOOD3" {
		t.Errorf("rows = %+v, %v", got.Rows, err)
	}
	_ = time.Now
}

func TestCompanyShowsTheNumbersBehindTheEvaluation(t *testing.T) {
	end := calendar.Date(2025, 12, 31)
	c := appfundamentals.CompanyData{Company: company("good", "x", "GOOD3"), Flows: perShare(years(1, 1, 1, 1, 1, 2), 5),
		Balance: &fundamentals.Balance{End: end, Equity: 5}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 5}}}
	r := &reader{companies: []appfundamentals.CompanyData{c}, quotes: map[string]appfundamentals.Quote{
		"GOOD3": {Close: 2, Day: calendar.Date(2026, 12, 22), Liquidity: 1}}}
	uc := appfundamentals.NewScreen(transactor{}, r, settingsStub{})
	user := identity.Identity{TenantID: uuid.New()}
	got, err := uc.Company(context.Background(), user, "GOOD3")
	if err != nil || len(got.Flows) != 6 || got.Quotes["GOOD3"].Close != 2 || *got.Evaluation.MarketCap != 10 {
		t.Fatalf("detail = %+v, %v", got, err)
	}
	if _, err := uc.Company(context.Background(), user, "NONE3"); !errors.Is(err, fundamentals.ErrUnknownCompany) {
		t.Errorf("unknown: %v", err)
	}
}

func TestScreenPricesCountsInThousandsWithTheProfitOfOneYear(t *testing.T) {
	end := calendar.Date(2025, 12, 31)
	flows := years(1, 1, 1, 1, 1, 6_558_475_000)
	flows[5].EPS = 2.29
	flows = append(flows,
		fundamentals.Flow{Start: calendar.Date(2025, 1, 1), End: calendar.Date(2025, 9, 30), ControllerIncome: -7_127_116_000, NetIncome: -7_127_116_000},
		fundamentals.Flow{Start: calendar.Date(2026, 1, 1), End: calendar.Date(2026, 9, 30), ControllerIncome: 4_931_662_000, NetIncome: 4_931_662_000})
	c := appfundamentals.CompanyData{Company: company("axia", "Energia", "AXIA3"), Flows: flows,
		Balance: &fundamentals.Balance{End: end, Equity: 1}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 2_372_787}}}
	got := appfundamentals.Evaluate(c, map[string]appfundamentals.Quote{"AXIA3": {Close: 10}}, fundamentals.DefaultThresholds())
	if got.MarketCap == nil || *got.MarketCap != 23_727_870_000 {
		t.Errorf("market cap = %v", got.MarketCap)
	}
}

func TestScreenFollowsSplitsAndLeavesUnclearCountsUnpriced(t *testing.T) {
	end := calendar.Date(2025, 12, 31)
	c := appfundamentals.CompanyData{Company: company("good", "x", "GOOD3"), Flows: perShare(years(1, 1, 1, 1, 1, 100), 100),
		Balance: &fundamentals.Balance{End: end, Equity: 500}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 100}},
		Gaps: map[string][]fundamentals.PriceGap{"GOOD3": {{Date: calendar.Date(2026, 5, 4), Before: 20, After: 10}}}}
	quotes := map[string]appfundamentals.Quote{"GOOD3": {Close: 10, Liquidity: 1}}
	// A split of 2 for 1: 200 shares at 10.
	if got := appfundamentals.Evaluate(c, quotes, fundamentals.DefaultThresholds()); got.MarketCap == nil || *got.MarketCap != 2000 {
		t.Errorf("after the split = %v", got.MarketCap)
	}
	c.Flows = years(1, 1, 1, 1, 1, 100) // no profit per share: the unit cannot be checked
	if got := appfundamentals.Evaluate(c, quotes, fundamentals.DefaultThresholds()); got.MarketCap != nil ||
		got.Metrics[fundamentals.PriceEarnings].Status != fundamentals.Unknown {
		t.Errorf("unverified count = %+v", got)
	}
}
