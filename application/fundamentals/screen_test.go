package fundamentals_test

import (
	"context"
	"errors"
	"maps"
	"math"
	"slices"
	"sync"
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
	// mu guards the fields below against the reads of the market in the
	// background.
	mu sync.Mutex
	// gate, when set, holds every read of the companies until it is closed;
	// fail fails them.
	gate      chan struct{}
	fail      error
	companies []appfundamentals.CompanyData
	quotes    map[string]appfundamentals.Quote
	sessions  int
	closes    map[string][]float64
	asked     []string
	version   string
	loads     int
}

// set changes the data while the market may be read in the background.
func (r *reader) set(change func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	change()
}

func (r *reader) loaded() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.loads
}

func (r *reader) Version(ctx context.Context) (string, error) {
	if ctx.Value(inTx{}) == nil {
		return "", errors.New("outside a transaction")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.version, nil
}

func (r *reader) Closes(_ context.Context, tickers []string, sessions int) (map[string][]float64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = append(r.asked, tickers...)
	if sessions != 63 {
		return nil, errors.New("not three months")
	}
	return r.closes, nil
}

func (r *reader) Companies(ctx context.Context) ([]appfundamentals.CompanyData, error) {
	r.mu.Lock()
	gate := r.gate
	r.mu.Unlock()
	if gate != nil {
		<-gate
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.loads++
	if ctx.Value(inTx{}) == nil {
		return nil, errors.New("outside a transaction")
	}
	if r.fail != nil {
		return nil, r.fail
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
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions = sessions
	return maps.Clone(r.quotes), nil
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
		// Priced so that the average dividend of five years yields above 6%.
		"GOOD3": {Close: 6, Day: day, Liquidity: 3e6}, "GOOD4": {Close: 5, Day: day, Liquidity: 9e6},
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
	// 50 × 6 + 50 × 5 = 550 for a profit of 100: P/L 5.5.
	if *g.Evaluation.MarketCap != 550 || *g.Evaluation.Metrics[fundamentals.PriceEarnings].Value != 5.5 || g.Position != 1 {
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
		Balance: &fundamentals.Balance{End: end, Equity: 5}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 5}},
		Releases: []fundamentals.Release{
			{CNPJ: "good", PeriodEnd: calendar.Date(2025, 12, 31), Received: calendar.Date(2026, 2, 25)},
			{CNPJ: "good", PeriodEnd: calendar.Date(2026, 9, 30), Received: calendar.Date(2026, 11, 4)},
		}}
	r := &reader{companies: []appfundamentals.CompanyData{c}, quotes: map[string]appfundamentals.Quote{
		"GOOD3": {Close: 2, Day: calendar.Date(2026, 12, 22), Liquidity: 1}}}
	uc := appfundamentals.NewScreen(transactor{}, r, settingsStub{})
	user := identity.Identity{TenantID: uuid.New()}
	got, err := uc.Company(context.Background(), user, "GOOD3")
	if err != nil || len(got.Flows) != 6 || got.Quotes["GOOD3"].Close != 2 || *got.Evaluation.MarketCap != 10 {
		t.Fatalf("detail = %+v, %v", got, err)
	}
	// The year of 2026 is due as that of 2025 was, after the last session.
	if got.NextRelease == nil || !got.NextRelease.Equal(calendar.Date(2027, 2, 25)) {
		t.Errorf("next release = %v", got.NextRelease)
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

// TestScreenFiltersSortsAndIgnores: required criteria leave out the shares
// that fail them, or whose data does not decide; a lowest tier keeps the
// better ones; ignored criteria leave the score and the rank; the order can
// follow any criterion or the traded value.
func TestScreenFiltersSortsAndIgnores(t *testing.T) {
	end := calendar.Date(2025, 12, 31)
	good := appfundamentals.CompanyData{Company: company("good", "Petróleo e Gás", "GOOD3", "GOOD4"), Flows: perShare(years(50, 60, 70, 80, 90, 100), 100),
		Balance: &fundamentals.Balance{End: end, Equity: 500}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 50, Preferred: 50}}}
	weak := appfundamentals.CompanyData{Company: company("weak", "Bancos", "WEAK3"), Flows: perShare(years(100, 90, 80, 70, 60, 10), 100),
		Balance: &fundamentals.Balance{End: end, Equity: 1000}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 100}}}
	// No profit per share: the count cannot be checked, so the market value
	// and the ratios on it are unknown.
	blind := appfundamentals.CompanyData{Company: company("blind", "Varejo", "BLND3"), Flows: years(50, 60, 70, 80, 90, 100),
		Balance: &fundamentals.Balance{End: end, Equity: 500}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 100}}}
	day := calendar.Date(2026, 12, 22)
	r := &reader{companies: []appfundamentals.CompanyData{weak, good, blind}, quotes: map[string]appfundamentals.Quote{
		// Priced so that the average dividend of five years yields above 6%.
		"GOOD3": {Close: 6, Day: day, Liquidity: 3e6}, "GOOD4": {Close: 5, Day: day, Liquidity: 9e6},
		"WEAK3": {Close: 9, Day: day, Liquidity: 5e6}, "BLND3": {Close: 9, Day: day, Liquidity: 4e6},
	}}
	uc := appfundamentals.NewScreen(transactor{}, r, settingsStub{})
	user := identity.Identity{TenantID: uuid.New()}
	tickers := func(in appfundamentals.ScreenInput) ([]string, appfundamentals.Screened) {
		t.Helper()
		in.User = user
		got, err := uc.Execute(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for i, row := range got.Rows {
			out = append(out, row.Ticker)
			if row.Position != i+1 {
				t.Errorf("%s at %d has position %d", row.Ticker, i+1, row.Position)
			}
		}
		return out, got
	}

	roe, gate := 0.2, 1.0
	_, overridden := tickers(appfundamentals.ScreenInput{Overrides: appfundamentals.Overrides{MinROE: &roe}, MinLiquidity: &gate})
	if overridden.Thresholds.MinROE != 0.2 || overridden.Defaults.MinROE != 0.12 || overridden.DefaultLiquidity != 2.5e6 || overridden.MinLiquidity != 1 {
		t.Errorf("thresholds %+v, defaults %+v", overridden.Thresholds, overridden.Defaults)
	}
	got, screened := tickers(appfundamentals.ScreenInput{Require: []fundamentals.Criterion{fundamentals.ProfitGrowth, fundamentals.DividendYield}})
	if !slices.Equal(got, []string{"GOOD4", "GOOD3"}) && !slices.Equal(got, []string{"GOOD3", "GOOD4"}) || screened.UnknownLeftOut != 1 {
		t.Errorf("required: %v, unknown left out %d", got, screened.UnknownLeftOut)
	}
	// The margin does not apply to a bank, so requiring it keeps the bank.
	if got, _ := tickers(appfundamentals.ScreenInput{Require: []fundamentals.Criterion{fundamentals.NetMargin}}); !slices.Contains(got, "WEAK3") {
		t.Errorf("margin required: %v", got)
	}
	_, all := tickers(appfundamentals.ScreenInput{})
	_, top := tickers(appfundamentals.ScreenInput{MinTier: fundamentals.Top})
	for _, row := range top.Rows {
		if row.Evaluation.Tier() != fundamentals.Top {
			t.Errorf("%s is %s", row.Ticker, row.Evaluation.Tier())
		}
	}
	if len(top.Rows) == 0 || len(top.Rows) >= len(all.Rows) {
		t.Errorf("top %d of %d", len(top.Rows), len(all.Rows))
	}

	_, ignored := tickers(appfundamentals.ScreenInput{Ignore: []fundamentals.Criterion{fundamentals.ProfitGrowth}})
	for i, row := range ignored.Rows {
		before := all.Rows[slices.IndexFunc(all.Rows, func(r appfundamentals.Row) bool { return r.Ticker == row.Ticker })]
		passed := before.Evaluation.Metrics[fundamentals.ProfitGrowth].Status == fundamentals.Pass
		if row.Evaluation.Applicable != before.Evaluation.Applicable-1 || passed && row.Evaluation.Score != before.Evaluation.Score-1 {
			t.Errorf("ignored %d: %+v", i, row.Evaluation)
		}
	}

	if got, _ := tickers(appfundamentals.ScreenInput{Sort: appfundamentals.ByLiquidity}); !slices.Equal(got, []string{"GOOD4", "WEAK3", "BLND3", "GOOD3"}) {
		t.Errorf("by liquidity: %v", got)
	}
	// Lower price to earnings first, the unknown last.
	if got, _ := tickers(appfundamentals.ScreenInput{Sort: appfundamentals.Sort(fundamentals.PriceEarnings)}); got[len(got)-1] != "BLND3" || got[0] != "GOOD3" && got[0] != "GOOD4" {
		t.Errorf("by P/E: %v", got)
	}
	if got, _ := tickers(appfundamentals.ScreenInput{Sort: appfundamentals.Sort(fundamentals.ReturnOnEquity)}); got[0] != "GOOD3" && got[0] != "GOOD4" {
		t.Errorf("by ROE: %v", got)
	}
	for _, s := range []appfundamentals.Sort{appfundamentals.ByRank, appfundamentals.ByScore, appfundamentals.ByLiquidity, "dividend_yield", "profit_growth"} {
		if !s.Valid() {
			t.Errorf("%s is not valid", s)
		}
	}
	if appfundamentals.Sort("tenant_id").Valid() {
		t.Error("an unknown sort is valid")
	}
}

// Each share comes with its last three months of closes, for a small
// chart, and the change of its last session; the order can follow the
// change, the market value and the P/VP too.
func TestScreenShowsTheTrendAndSortsByMarketMeasures(t *testing.T) {
	end := calendar.Date(2025, 12, 31)
	company := func(name, ticker string, equity fundamentals.Money) appfundamentals.CompanyData {
		return appfundamentals.CompanyData{Company: company(name, "x", ticker), Flows: perShare(years(50, 60, 70, 80, 90, 100), 100),
			Balance: &fundamentals.Balance{End: end, Equity: equity}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 100}}}
	}
	day := calendar.Date(2026, 12, 22)
	r := &reader{companies: []appfundamentals.CompanyData{company("a", "AAAA3", 100), company("b", "BBBB3", 1000)},
		quotes: map[string]appfundamentals.Quote{"AAAA3": {Close: 10, Day: day, Liquidity: 3e6}, "BBBB3": {Close: 20, Day: day, Liquidity: 3e6}},
		closes: map[string][]float64{"AAAA3": {8, 9, 9, 10}, "BBBB3": {22, 20}}}
	uc := appfundamentals.NewScreen(transactor{}, r, settingsStub{})
	user := identity.Identity{TenantID: uuid.New()}
	order := func(sort appfundamentals.Sort) []string {
		t.Helper()
		got, err := uc.Execute(context.Background(), appfundamentals.ScreenInput{User: user, Sort: sort})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, row := range got.Rows {
			out = append(out, row.Ticker)
		}
		return out
	}
	got, err := uc.Execute(context.Background(), appfundamentals.ScreenInput{User: user, Sort: appfundamentals.ByChange})
	if err != nil {
		t.Fatal(err)
	}
	a := got.Rows[0]
	if a.Ticker != "AAAA3" || !slices.Equal(a.Closes, []float64{8, 9, 9, 10}) || a.Change == nil || math.Abs(*a.Change-1.0/9) > 1e-9 {
		t.Errorf("first = %s %v %v", a.Ticker, a.Closes, a.Change)
	}
	if b := got.Rows[1]; b.Change == nil || math.Abs(*b.Change+1.0/11) > 1e-9 {
		t.Errorf("second change = %v", b.Change)
	}
	// AAAA3 is worth 1,000 for an equity of 100: P/VP 10; BBBB3 2,000 for 1,000: P/VP 2.
	if got := order(appfundamentals.ByPriceToBook); !slices.Equal(got, []string{"BBBB3", "AAAA3"}) {
		t.Errorf("by P/VP = %v", got)
	}
	if got := order(appfundamentals.ByMarketCap); !slices.Equal(got, []string{"BBBB3", "AAAA3"}) {
		t.Errorf("by market value = %v", got)
	}
	if !slices.Contains(r.asked, "AAAA3") || !slices.Contains(r.asked, "BBBB3") {
		t.Errorf("closes asked for %v", r.asked)
	}
	for _, s := range []appfundamentals.Sort{appfundamentals.ByChange, appfundamentals.ByPriceToBook, appfundamentals.ByMarketCap} {
		if !s.Valid() {
			t.Errorf("%s is not valid", s)
		}
	}
}

func TestScreenReadsTheMarketOncePerVersionOfTheData(t *testing.T) {
	end := calendar.Date(2025, 12, 31)
	c := appfundamentals.CompanyData{Company: company("good", "x", "GOOD3"), Flows: perShare(years(1, 1, 1, 1, 1, 2), 5),
		Balance: &fundamentals.Balance{End: end, Equity: 5}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 5}}}
	r := &reader{version: "2026-12-22", companies: []appfundamentals.CompanyData{c},
		quotes: map[string]appfundamentals.Quote{"GOOD3": {Close: 2, Day: calendar.Date(2026, 12, 22), Liquidity: 3e6}},
		closes: map[string][]float64{"GOOD3": {1.9, 2}}}
	uc := appfundamentals.NewScreen(transactor{}, r, settingsStub{})
	user := identity.Identity{TenantID: uuid.New()}
	for range 3 {
		got, err := uc.Execute(context.Background(), appfundamentals.ScreenInput{User: user})
		if err != nil || len(got.Rows) != 1 || len(got.Rows[0].Closes) != 2 {
			t.Fatalf("rows = %+v, %v", got.Rows, err)
		}
	}
	if _, err := uc.Company(context.Background(), user, "GOOD3"); err != nil {
		t.Fatal(err)
	}
	if r.loads != 1 || len(r.asked) != 1 {
		t.Errorf("loads = %d, closes asked %v", r.loads, r.asked)
	}
	// A new session or a new import reads the market again, in the
	// background: the screens meanwhile get the market already read.
	gate := make(chan struct{})
	r.set(func() {
		r.version, r.gate = "2026-12-23", gate
		r.quotes["GOOD3"] = appfundamentals.Quote{Close: 3, Day: calendar.Date(2026, 12, 23), Liquidity: 3e6}
	})
	for range 3 {
		got, err := uc.Execute(context.Background(), appfundamentals.ScreenInput{User: user})
		if err != nil || got.Rows[0].Quote.Close != 2 {
			t.Fatalf("while reading again: %+v, %v", got.Rows, err)
		}
	}
	close(gate)
	waitForClose(t, uc, user, 3)
	if loads := r.loaded(); loads != 2 {
		t.Errorf("the new version was read %d times, want once", loads-1)
	}
	r.set(func() { r.gate = nil })
	// Warm reads it ahead of the first screen.
	r.set(func() { r.version = "2026-12-24" })
	if err := uc.Warm(context.Background()); err != nil || r.loaded() != 3 {
		t.Errorf("warm: %v, loads %d", err, r.loaded())
	}
}

// waitForClose screens until the share is priced at a close, read in the
// background.
func waitForClose(t *testing.T, uc *appfundamentals.Screen, user identity.Identity, want float64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := uc.Execute(context.Background(), appfundamentals.ScreenInput{User: user})
		if err == nil && len(got.Rows) == 1 && got.Rows[0].Quote.Close == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("close never became %v: %+v, %v", want, got.Rows, err)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestScreenKeepsTheMarketWhenReadingItAgainFails(t *testing.T) {
	end := calendar.Date(2025, 12, 31)
	c := appfundamentals.CompanyData{Company: company("good", "x", "GOOD3"), Flows: perShare(years(1, 1, 1, 1, 1, 2), 5),
		Balance: &fundamentals.Balance{End: end, Equity: 5}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 5}}}
	r := &reader{version: "1", companies: []appfundamentals.CompanyData{c},
		quotes: map[string]appfundamentals.Quote{"GOOD3": {Close: 2, Day: calendar.Date(2026, 12, 22), Liquidity: 3e6}}}
	uc := appfundamentals.NewScreen(transactor{}, r, settingsStub{})
	user := identity.Identity{TenantID: uuid.New()}
	if err := uc.Warm(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.set(func() { r.version, r.fail = "2", errors.New("database down") })
	deadline := time.Now().Add(5 * time.Second)
	for r.loaded() < 2 {
		if time.Now().After(deadline) {
			t.Fatal("the new version was never read")
		}
		if _, err := uc.Execute(context.Background(), appfundamentals.ScreenInput{User: user}); err != nil {
			t.Fatalf("a failed read in the background failed the screen: %v", err)
		}
		time.Sleep(time.Millisecond)
	}
	// The next screen tries again and gets the new market.
	r.set(func() {
		r.fail = nil
		r.quotes["GOOD3"] = appfundamentals.Quote{Close: 3, Day: calendar.Date(2026, 12, 23), Liquidity: 3e6}
	})
	waitForClose(t, uc, user, 3)
}

func TestScreenWithoutAMarketFailsWhenItCannotReadIt(t *testing.T) {
	r := &reader{version: "1", fail: errors.New("database down")}
	uc := appfundamentals.NewScreen(transactor{}, r, settingsStub{})
	if _, err := uc.Execute(context.Background(), appfundamentals.ScreenInput{User: identity.Identity{TenantID: uuid.New()}}); err == nil {
		t.Fatal("screened without a market")
	}
}

func TestScreensWaitingForTheFirstMarketReadItOnce(t *testing.T) {
	end := calendar.Date(2025, 12, 31)
	c := appfundamentals.CompanyData{Company: company("good", "x", "GOOD3"), Flows: perShare(years(1, 1, 1, 1, 1, 2), 5),
		Balance: &fundamentals.Balance{End: end, Equity: 5}, Capitals: []fundamentals.Capital{{End: end, Ordinary: 5}}}
	gate := make(chan struct{})
	r := &reader{version: "1", gate: gate, companies: []appfundamentals.CompanyData{c},
		quotes: map[string]appfundamentals.Quote{"GOOD3": {Close: 2, Day: calendar.Date(2026, 12, 22), Liquidity: 3e6}}}
	uc := appfundamentals.NewScreen(transactor{}, r, settingsStub{})
	user := identity.Identity{TenantID: uuid.New()}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := uc.Execute(context.Background(), appfundamentals.ScreenInput{User: user}); err != nil {
				t.Error(err)
			}
		})
	}
	time.Sleep(20 * time.Millisecond)
	close(gate)
	wg.Wait()
	if loads := r.loaded(); loads != 1 {
		t.Errorf("the market was read %d times, want once", loads)
	}
}
