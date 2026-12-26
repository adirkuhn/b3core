package httpapi_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	validator "github.com/pb33f/libopenapi-validator"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type fakeRateTrades struct{ *fakeDesk }

func (f fakeRateTrades) Execute(_ context.Context, in appstrategy.RateTradesInput) (appstrategy.RateTradeList, error) {
	f.rates = in
	day := friday
	candidates := strategy.RateTrades(41.04, day, []market.OptionQuote{
		{Ticker: "PETRA370", Expiry: january, Kind: pricing.Call, Strike: 29.44, Close: 12.31, Bid: new(12.2), Trades: 30, Volume: 9e5},
		{Ticker: "PETRA380", Expiry: january, Kind: pricing.Call, Strike: 38, Close: 3.1, Trades: 2, Volume: 1e4},
		{Ticker: "PETRA360", Expiry: january, Kind: pricing.Call, Strike: 36, Close: 5.5, Trades: 5, Volume: 3e4},
	}, 0.15, strategy.Fees{})
	return appstrategy.RateTradeList{Ticker: in.Ticker, Date: day, Spot: 41.04, Selic: 0.15, Candidates: candidates}, f.err
}

func TestRateTradesAreListedAndPaged(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for name, tt := range map[string]struct {
		query  string
		status int
		want   string
	}{
		"all":          {"", 200, `"total":3`},
		"a page":       {"?limit=2", 200, `"next_cursor":"2"`},
		"the last":     {"?limit=2&cursor=2", 200, `"items":[{"ticker":"PETRA360"`},
		"sorted":       {"?sort=protection&min_return=0.01&expiry=2027-01-15", 200, ""},
		"a bad sort":   {"?sort=ticker", 400, "INVALID_PARAMETER"},
		"a bad return": {"?min_return=2", 400, "INVALID_PARAMETER"},
		"a bad expiry": {"?expiry=soon", 400, "INVALID_PARAMETER"},
	} {
		t.Run(name, func(t *testing.T) {
			f, w := newFakes(), httptest.NewRecorder()
			r := withSession(jsonRequest("GET", "/api/v1/assets/PETR4/rate-trades"+tt.query, ""))
			f.api(t).ServeHTTP(w, r)
			if w.Code != tt.status || !strings.Contains(w.Body.String(), tt.want) {
				t.Fatalf("got %d %s", w.Code, w.Body)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s", p.Message, p.Reason)
				}
			}
			if name == "sorted" && (f.desk.rates.Sort != appstrategy.ByProtection || *f.desk.rates.MinReturn != 0.01 ||
				f.desk.rates.Expiry.Format("2006-01-02") != "2027-01-15" || f.desk.rates.Ticker != "PETR4") {
				t.Errorf("input = %+v", f.desk.rates)
			}
		})
	}
}
