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

type fakeFarPuts struct{ *fakeDesk }

func (f fakeFarPuts) Execute(_ context.Context, in appstrategy.FarPutsInput) (appstrategy.FarPutList, error) {
	f.far = in
	candidates := strategy.FarPuts(41.04, friday, []market.OptionQuote{
		{Ticker: "PETRM360", Expiry: january, Kind: pricing.Put, Strike: 36, Close: 0.12, Bid: new(0.11), Trades: 40, Volume: 12000},
		{Ticker: "PETRM370", Expiry: january, Kind: pricing.Put, Strike: 37, Close: 0.25, Trades: 9, Volume: 4000},
		{Ticker: "PETRM380", Expiry: january, Kind: pricing.Put, Strike: 38, Close: 0.45, Trades: 3, Volume: 1000},
	}, 0.15, 0, 1, strategy.Fees{})
	return appstrategy.FarPutList{Ticker: in.Ticker, Date: friday, Spot: 41.04, Selic: 0.15, Candidates: candidates}, f.err
}

func TestFarPutsAreListedAndPaged(t *testing.T) {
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
		"the last":     {"?limit=2&cursor=2", 200, `"items":[{"ticker":"PETRM380"`},
		"stressed":     {"", 200, `"stress":[{"fall":0.1,`},
		"sorted":       {"?sort=distance&min_return=0.001&expiry=2027-01-15", 200, ""},
		"a bad sort":   {"?sort=ticker", 400, "INVALID_PARAMETER"},
		"a bad return": {"?min_return=2", 400, "INVALID_PARAMETER"},
		"a bad expiry": {"?expiry=soon", 400, "INVALID_PARAMETER"},
	} {
		t.Run(name, func(t *testing.T) {
			f, w := newFakes(), httptest.NewRecorder()
			r := withSession(jsonRequest("GET", "/api/v1/assets/PETR4/far-puts"+tt.query, ""))
			f.api(t).ServeHTTP(w, r)
			if w.Code != tt.status || !strings.Contains(w.Body.String(), tt.want) {
				t.Fatalf("got %d %s", w.Code, w.Body)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s", p.Message, p.Reason)
				}
			}
			if name == "sorted" && (f.desk.far.Sort != appstrategy.FarByDistance || *f.desk.far.MinReturn != 0.001 ||
				f.desk.far.Expiry.Format("2006-01-02") != "2027-01-15" || f.desk.far.Ticker != "PETR4" || f.desk.far.User.UserID == [16]byte{}) {
				t.Errorf("input = %+v", f.desk.far)
			}
		})
	}
}
