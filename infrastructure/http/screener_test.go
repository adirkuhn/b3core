package httpapi_test

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	validator "github.com/pb33f/libopenapi-validator"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/domain/identity"
)

type fakeScreener struct{ *fakes }

func sampleEvaluation() fundamentals.Evaluation {
	value := func(v float64) *float64 { return &v }
	return fundamentals.Evaluation{Score: 4, Applicable: 4, MarketCap: value(1e9), AsOf: calendar.Date(2026, 9, 30),
		Metrics: map[fundamentals.Criterion]fundamentals.Metric{
			fundamentals.DividendYield:   {Status: fundamentals.Pass, Value: value(0.08)},
			fundamentals.PriceEarnings:   {Status: fundamentals.Pass, Value: value(6)},
			fundamentals.ReturnOnEquity:  {Status: fundamentals.Pass, Value: value(0.2)},
			fundamentals.NetMargin:       {Status: fundamentals.NotApplicable},
			fundamentals.NetDebtToEBITDA: {Status: fundamentals.NotApplicable},
			fundamentals.ProfitGrowth:    {Status: fundamentals.Pass, Value: value(math.Inf(1))},
		},
		TrailingYield: value(0.3), Payout: value(1.4), Payout5y: value(0.6), PriceEarnings5y: value(7), PriceToBook: value(1.1),
		Flags: []fundamentals.Flag{fundamentals.DividendMayNotRepeat}}
}

// The numbers behind the dividend yield come along, so that a person sees
// when it may not repeat.
func TestScreenerShowsWhatTheYieldRestsOn(t *testing.T) {
	f := newFakes()
	r, w := withSession(jsonRequest("GET", "/api/v1/assets/BANK4/fundamentals", "")), httptest.NewRecorder()
	f.api(t).ServeHTTP(w, r)
	for _, want := range []string{`"trailing_yield":0.3`, `"payout":1.4`, `"payout_5y":0.6`, `"price_earnings_5y":7`, `"price_to_book":1.1`,
		`"flags":["dividend_may_not_repeat"]`, `"next_release":"2027-02-25"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("missing %s in %s", want, w.Body)
		}
	}
}

func (f fakeScreener) Execute(_ context.Context, in appfundamentals.ScreenInput) (appfundamentals.Screened, error) {
	f.screened = in
	row := appfundamentals.Row{Ticker: "BANK4", Class: fundamentals.Preferred, Rank: 3, Position: 1,
		Company:    fundamentals.Company{CNPJ: "11.111.111/0001-11", Name: "Bank", Sector: "Bancos"},
		Quote:      appfundamentals.Quote{Close: 30, Day: calendar.Date(2026, 12, 22), Liquidity: 9e6},
		Evaluation: sampleEvaluation(), Closes: []float64{29, 30}, Change: new(1.0 / 29)}
	second := row
	second.Ticker, second.Class, second.Position = "BANK3", fundamentals.Ordinary, 2
	return appfundamentals.Screened{Rows: []appfundamentals.Row{row, second}, Sectors: []string{"Bancos"},
		Thresholds: fundamentals.DefaultThresholds(), MinLiquidity: 2.5e6, Defaults: fundamentals.DefaultThresholds(), DefaultLiquidity: 3e6,
		Sessions: 21, UnknownLeftOut: 4}, f.err
}

func (f fakeScreener) Company(_ context.Context, _ identity.Identity, ticker string) (appfundamentals.Detail, error) {
	end := calendar.Date(2025, 12, 31)
	return appfundamentals.Detail{CompanyData: appfundamentals.CompanyData{
		Company: fundamentals.Company{CNPJ: "11.111.111/0001-11", CVMCode: "009999", Name: "Bank", Sector: "Bancos",
			Listings: []fundamentals.Listing{{Ticker: ticker, Class: fundamentals.Preferred}, {Ticker: "BANK3", Class: fundamentals.Ordinary}}},
		Flows: []fundamentals.Flow{{Start: calendar.Date(2025, 1, 1), End: end, Revenue: 100, NetIncome: 10, ControllerIncome: 10, EPS: 1.2, ValueAdded: true},
			{Start: calendar.Date(2026, 1, 1), End: calendar.Date(2026, 9, 30), Revenue: 80, NetIncome: 8, ControllerIncome: 8}},
		Balance:  &fundamentals.Balance{End: end, Equity: 50},
		Capitals: []fundamentals.Capital{{End: end, Ordinary: 5, Preferred: 5}},
		Basis:    fundamentals.Individual},
		Shares:     fundamentals.ShareCount{End: end, Ordinary: 5000, Preferred: 5000, Verified: true, Split: true},
		Quotes:     map[string]appfundamentals.Quote{ticker: {Close: 30, Day: calendar.Date(2026, 12, 22), Liquidity: 9e6}},
		Evaluation: sampleEvaluation(), Thresholds: fundamentals.DefaultThresholds(), NextRelease: new(calendar.Date(2027, 2, 25))}, f.err
}

func TestScreenerResponsesMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for name, tt := range map[string]struct {
		path   string
		err    error
		status int
		code   string
	}{
		"screen":        {"/api/v1/screener?sector=Bancos&min_liquidity=0&max_price_earnings=20", nil, 200, ""},
		"page":          {"/api/v1/screener?limit=1&cursor=1", nil, 200, ""},
		"bad number":    {"/api/v1/screener?min_net_margin=2", nil, 400, "INVALID_PARAMETER"},
		"not a number":  {"/api/v1/screener?min_liquidity=NaN", nil, 400, "INVALID_PARAMETER"},
		"bad cursor":    {"/api/v1/screener?cursor=-1", nil, 400, "INVALID_PARAMETER"},
		"long sector":   {"/api/v1/screener?sector=" + strings.Repeat("x", 201), nil, 400, "INVALID_PARAMETER"},
		"modes":         {"/api/v1/screener?require=dividend_yield,net_margin&ignore=profit_growth&min_score=good&sort=price_earnings&min_profit_growth=-0.1", nil, 200, ""},
		"bad criterion": {"/api/v1/screener?require=tenant_id", nil, 400, "INVALID_PARAMETER"},
		"both modes":    {"/api/v1/screener?require=net_margin&ignore=net_margin", nil, 400, "INVALID_PARAMETER"},
		"bad sort":      {"/api/v1/screener?sort=name", nil, 400, "INVALID_PARAMETER"},
		"market sort":   {"/api/v1/screener?sort=price_to_book", nil, 200, ""},
		"bad score":     {"/api/v1/screener?min_score=best", nil, 400, "INVALID_PARAMETER"},
		"fundamentals":  {"/api/v1/assets/BANK4/fundamentals", nil, 200, ""},
		"unknown":       {"/api/v1/assets/BANK4/fundamentals", fundamentals.ErrUnknownCompany, 404, "NOT_FOUND"},
		"bad ticker":    {"/api/v1/assets/bank/fundamentals", nil, 400, "INVALID_PARAMETER"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakes()
			f.err = tt.err
			r, w := withSession(jsonRequest("GET", tt.path, "")), httptest.NewRecorder()
			f.api(t).ServeHTTP(w, r)
			if w.Code != tt.status || tt.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tt.code+`"`) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s", p.Message, p.Reason)
				}
			}
		})
	}
}

func TestScreenerPassesTheOverrides(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/screener?limit=1&min_dividend_yield=0.08&sector=Bancos", "")))
	if w.Code != http.StatusOK {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	in := f.screened
	if in.User.UserID != f.user.UserID || in.Sector != "Bancos" || *in.Overrides.MinDividendYield != 0.08 || in.MinLiquidity != nil {
		t.Errorf("input = %+v", in)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"next_cursor":"1"`) || !strings.Contains(body, `"total":2`) || !strings.Contains(body, `"profit_growth":{"status":"pass"}`) {
		t.Errorf("body = %s", body)
	}
}

func TestScreenerPassesTheModesAndTheOrder(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET",
		"/api/v1/screener?require=dividend_yield,return_on_equity&ignore=profit_growth&min_score=fair&sort=liquidity&min_profit_growth=0.05", "")))
	if w.Code != http.StatusOK {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	in := f.screened
	if !slices.Equal(in.Require, []fundamentals.Criterion{fundamentals.DividendYield, fundamentals.ReturnOnEquity}) ||
		!slices.Equal(in.Ignore, []fundamentals.Criterion{fundamentals.ProfitGrowth}) || in.MinTier != fundamentals.Decent ||
		in.Sort != appfundamentals.ByLiquidity || *in.Overrides.MinGrowth != 0.05 {
		t.Errorf("input = %+v", in)
	}
	if body := w.Body.String(); !strings.Contains(body, `"unknown_left_out":4`) || !strings.Contains(body, `"min_profit_growth":0`) ||
		!strings.Contains(body, `"defaults":{"min_liquidity":3000000,`) {
		t.Errorf("body = %s", body)
	}
	f.api(t).ServeHTTP(httptest.NewRecorder(), withSession(jsonRequest("GET", "/api/v1/screener?min_score=good", "")))
	if f.screened.MinTier != fundamentals.Top {
		t.Errorf("good = %q", f.screened.MinTier)
	}
}

func TestFundamentalsLeaveOutWhatWasNotFiled(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/assets/BANK4/fundamentals", "")))
	var got struct {
		Company struct {
			Financial bool `json:"financial"`
		} `json:"company"`
		Periods []map[string]any `json:"periods"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Periods) != 2 {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	// Newest first: the quarters of 2026 have no statement of value added.
	if _, ok := got.Periods[0]["dividends"]; ok || got.Periods[0]["d_and_a"] != nil {
		t.Errorf("unfiled figures are shown: %v", got.Periods[0])
	}
	if _, ok := got.Periods[1]["dividends"]; !ok {
		t.Errorf("filed figures are missing: %v", got.Periods[1])
	}
	if !strings.Contains(w.Body.String(), `"shares":{"end":"2025-12-31","ordinary":5000,"preferred":5000,"verified":true,"split":true,"jump":false}`) {
		t.Errorf("shares: %s", w.Body)
	}
	if !strings.Contains(w.Body.String(), `"basis":"individual"`) {
		t.Errorf("basis: %s", w.Body)
	}
	if !got.Company.Financial {
		t.Error("a bank is not marked financial")
	}
}

func TestScreenerRowsCarryTheirTrend(t *testing.T) {
	f := newFakes()
	r, w := withSession(jsonRequest("GET", "/api/v1/screener?sort=change", "")), httptest.NewRecorder()
	f.api(t).ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), `"closes":[29,30]`) || !strings.Contains(w.Body.String(), `"change":0.0344`) {
		t.Errorf("body = %s", w.Body)
	}
	if f.screened.Sort != appfundamentals.ByChange {
		t.Errorf("sort = %s", f.screened.Sort)
	}
}
