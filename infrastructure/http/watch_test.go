package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	validator "github.com/pb33f/libopenapi-validator"

	appwatch "github.com/adirkuhn/b3core/application/watch"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
)

// fakeWatchlist implements the use cases of the watchlist.
type fakeWatchlist struct {
	*fakes
	item  appwatch.SaveItemInput
	entry appwatch.SaveEntryInput
}

func (f *fakeWatchlist) List(context.Context, identity.Identity) ([]appwatch.Summary, error) {
	day := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	level := 40.0
	idea := strategy.Scenario{Key: strategy.Key{Underlying: "PETR4", Structure: "fence"}, Date: day, Expiry: day.AddDate(0, 1, 0),
		Legs: strategy.Position{{Side: strategy.Sell, Instrument: strategy.Call, Strike: 40, Price: 0.5, Quantity: 1}},
		Idea: &strategy.Idea{Structure: "fence", ProbChart: 0.6, ProbTheoretical: 0.55}}
	return []appwatch.Summary{{
		Item:   watch.Item{Ticker: "PETR4", BuyBelow: new(36.0), UpdatedAt: day, Entries: []watch.Entry{{Structure: "fence", Target: -0.3, UpdatedAt: day}}},
		Last:   &market.AssetBar{Bar: chart.Bar{Date: day, Open: 36.9, High: 37.1, Low: 35.8, Close: 36.2}},
		Before: &market.AssetBar{Bar: chart.Bar{Date: day.AddDate(0, 0, -1), Close: 36.65}},
		Signals: []chart.ListedSignal{{Signal: chart.Signal{Ticker: "PETR4", Setup: chart.Setup{Name: chart.RSIDivergence, Direction: chart.Bearish,
			Date: day, Level: &level, Status: chart.SetupPending}}}},
		Ideas: []strategy.Scenario{idea},
	}}, f.err
}
func (f *fakeWatchlist) Save(_ context.Context, in appwatch.SaveItemInput) (watch.Item, error) {
	f.item = in
	return watch.Item{Ticker: in.Ticker, BuyBelow: in.BuyBelow, SellAbove: in.SellAbove, UpdatedAt: time.Now()}, f.err
}
func (f *fakeWatchlist) Remove(context.Context, identity.Identity, string, events.Origin) error {
	return f.err
}
func (f *fakeWatchlist) SaveEntry(_ context.Context, in appwatch.SaveEntryInput) (watch.Entry, error) {
	f.entry = in
	return watch.Entry{Structure: in.Structure, Target: in.Target, UpdatedAt: time.Now()}, f.err
}
func (f *fakeWatchlist) RemoveEntry(context.Context, identity.Identity, string, strategy.Structure, events.Origin) error {
	return f.err
}

func TestWatchResponsesMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, tt := range []struct {
		method, path, body string
		err                error
		status             int
		code               string
	}{
		{"GET", "/watchlist", "", nil, 200, ""},
		{"PUT", "/watchlist/PETR4", `{"buy_below":36,"sell_above":41.5}`, nil, 200, ""},
		{"PUT", "/watchlist/PETR4", `{}`, nil, 200, ""},
		{"PUT", "/watchlist/PETR4", `{"buy_below":-1}`, nil, 400, "VALIDATION_FAILED"},
		{"PUT", "/watchlist/PETR4", `{"stop":1}`, nil, 400, "MALFORMED_BODY"},
		{"PUT", "/watchlist/PETR4", `{"buy_below":40,"sell_above":36}`, watch.ErrInvalid, 400, "VALIDATION_FAILED"},
		{"PUT", "/watchlist/NONE3", `{}`, watch.ErrUnknownAsset, 404, "NOT_FOUND"},
		{"PUT", "/watchlist/PETR4", `{}`, watch.ErrFull, 409, "WATCHLIST_FULL"},
		{"PUT", "/watchlist/petr4", `{}`, nil, 400, "INVALID_PARAMETER"},
		{"DELETE", "/watchlist/PETR4", "", nil, 204, ""},
		{"DELETE", "/watchlist/PETR4", "", watch.ErrNotFound, 404, "NOT_FOUND"},
		{"PUT", "/watchlist/PETR4/entries/fence", `{"target":-0.3}`, nil, 200, ""},
		{"PUT", "/watchlist/PETR4/entries/fence", `{}`, nil, 400, "VALIDATION_FAILED"},
		{"PUT", "/watchlist/PETR4/entries/fence", `{"target":-0.3}`, watch.ErrNotFound, 404, "NOT_FOUND"},
		{"PUT", "/watchlist/PETR4/entries/fence", `{"target":-0.3}`, watch.ErrFull, 409, "WATCHLIST_FULL"},
		{"PUT", "/watchlist/PETR4/entries/custom", `{"target":1}`, nil, 400, "INVALID_PARAMETER"},
		{"DELETE", "/watchlist/PETR4/entries/fence", "", nil, 204, ""},
		{"DELETE", "/watchlist/PETR4/entries/fence", "", watch.ErrNotFound, 404, "NOT_FOUND"},
		{"GET", "/signals?setup=rsi_divergence", "", nil, 200, ""},
		{"GET", "/signals?setup=false_breakout", "", nil, 200, ""},
		{"GET", "/signals?setup=moon", "", nil, 400, "INVALID_PARAMETER"},
	} {
		t.Run(tt.method+tt.path+tt.code, func(t *testing.T) {
			f := newFakes()
			f.err = tt.err
			r, w := withSession(jsonRequest(tt.method, "/api/v1"+tt.path, tt.body)), httptest.NewRecorder()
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

func TestTheWatchlistShowsTheSessionAndTheIdeas(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/watchlist", "")))
	for _, want := range []string{`"ticker":"PETR4"`, `"buy_below":36`, `"change":-0.0123`, `"close":36.2`, `"cost":-0.5`,
		`"prob_theoretical":0.55`, `"name":"rsi_divergence"`, `"target":-0.3`, `"idea":{"structure":"fence"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("body %s lacks %s", w.Body, want)
		}
	}
}

func TestTheWatchlistTakesTheUserFromTheSession(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("PUT", "/api/v1/watchlist/VALE3", `{"sell_above":70}`)))
	if w.Code != 200 || f.watch.item.User.UserID != f.user.UserID || f.watch.item.Ticker != "VALE3" || f.watch.item.BuyBelow != nil ||
		*f.watch.item.SellAbove != 70 || f.watch.item.Origin.ActorURI == "" {
		t.Errorf("got %d, input %+v", w.Code, f.watch.item)
	}
	w = httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("PUT", "/api/v1/watchlist/VALE3/entries/leveraged_fence", `{"target":0}`)))
	if w.Code != 200 || f.watch.entry.Structure != "leveraged_fence" || f.watch.entry.Target != 0 || f.watch.entry.Ticker != "VALE3" {
		t.Errorf("got %d, input %+v", w.Code, f.watch.entry)
	}
}

func TestOtherOriginsCannotChangeTheWatchlist(t *testing.T) {
	for _, r := range []*http.Request{
		jsonRequest("PUT", "/api/v1/watchlist/PETR4", `{"buy_below":36}`),
		jsonRequest("DELETE", "/api/v1/watchlist/PETR4", ""),
		jsonRequest("PUT", "/api/v1/watchlist/PETR4/entries/fence", `{"target":-0.3}`),
		jsonRequest("DELETE", "/api/v1/watchlist/PETR4/entries/fence", ""),
	} {
		f := newFakes()
		r = withSession(r)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		w := httptest.NewRecorder()
		f.api(t).ServeHTTP(w, r)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "CROSS_ORIGIN") || f.watch.item.Ticker != "" ||
			f.watch.entry.Ticker != "" {
			t.Errorf("%s %s: got %d %s", r.Method, r.URL, w.Code, w.Body)
		}
	}
}
