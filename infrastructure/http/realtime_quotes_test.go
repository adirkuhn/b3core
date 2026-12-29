package httpapi_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	validator "github.com/pb33f/libopenapi-validator"

	app "github.com/adirkuhn/b3core/application/identity"
	apprealtime "github.com/adirkuhn/b3core/application/realtime"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type fakeQuotes struct {
	push    apprealtime.PushQuotesInput
	asked   []string
	user    identity.Identity
	chain   bool
	pushErr error
	marked  string
}

func (f *fakeQuotes) Execute(_ context.Context, in apprealtime.PushQuotesInput) (apprealtime.PushedQuotes, error) {
	f.push = in
	return apprealtime.PushedQuotes{Kept: len(in.Quotes)}, f.pushErr
}

func (f *fakeQuotes) Latest(_ context.Context, user identity.Identity, tickers []string) ([]realtime.Quote, error) {
	f.user, f.asked = user, tickers
	at := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	return []realtime.Quote{{Ticker: tickers[0], Last: new(7.75), Bid: new(7.66), Ask: new(7.71), Trades: new(int64(2)), TradedAt: &at, QuotedAt: at}}, nil
}

func (f *fakeQuotes) Underlying(_ context.Context, user identity.Identity, share string) ([]realtime.Quote, error) {
	f.user, f.asked = user, []string{share}
	if realtime.IsOption(share) {
		return nil, realtime.ErrInvalid
	}
	at := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	return []realtime.Quote{{Ticker: share, Last: new(41.0), QuotedAt: at}, {Ticker: "PETRA359", Bid: new(7.66), Ask: new(7.71), QuotedAt: at}}, nil
}

func (f *fakeQuotes) Stats(_ context.Context, user identity.Identity, share string) (apprealtime.Stats, error) {
	f.user, f.asked = user, []string{share}
	median, p90 := 0.04, 0.09
	return apprealtime.Stats{Volatility: new(0.28), Minutes: 420,
		Spreads: []realtime.SpreadStat{{Ticker: "PETRA41", Minutes: 300, BothSides: 280, Median: &median, P90: &p90}}}, nil
}

func (f *fakeQuotes) History(_ context.Context, user identity.Identity, ticker string) ([]realtime.Quote, error) {
	f.user, f.asked = user, []string{ticker}
	return []realtime.Quote{{Ticker: ticker, Bid: new(7.66), QuotedAt: time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)}}, nil
}

type liveChain struct{ *fakeQuotes }

func (f liveChain) Execute(_ context.Context, user identity.Identity, share string, expiry *time.Time) (apprealtime.LiveChainOutput, error) {
	f.user, f.asked = user, []string{share}
	if share == "VALE3" {
		return apprealtime.LiveChainOutput{}, realtime.ErrNoLiveQuote
	}
	if expiry != nil && expiry.Day() != 15 {
		return apprealtime.LiveChainOutput{}, realtime.ErrInvalid
	}
	at := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	return apprealtime.LiveChainOutput{Spot: 41.5, QuotedAt: at, Expiry: time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC),
		Items: []apprealtime.LiveOption{{Ticker: "PETRA41", QuotedAt: at,
			Valued: realtime.Valued{Mid: 2, Volatility: 0.31, Greeks: pricing.Greeks{Delta: 0.55, Gamma: 0.1, Theta: -0.02, Vega: 0.05}}}}}, nil
}

type liveIdeas struct{ *fakeQuotes }

func (f liveIdeas) Execute(_ context.Context, user identity.Identity, share string) (appstrategy.LiveIdeas, error) {
	f.user, f.asked = user, []string{share}
	if share == "VALE3" {
		return appstrategy.LiveIdeas{}, realtime.ErrNoLiveQuote
	}
	at := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	legs := strategy.Position{{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "PETRA41", Strike: 41, Price: 2.1, Quantity: 1},
		{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "PETRA44", Strike: 44, Price: 0.75, Quantity: 1}}
	s := strategy.Suggestion{Key: strategy.Key{Underlying: share, Structure: strategy.BullCallSpread, Regime: chart.Uptrend,
		Bracket: strategy.Bracket("low"), Season: strategy.Season("ordinary")}, Date: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC),
		Idea: strategy.Idea{Structure: strategy.BullCallSpread, Expiry: time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC), Legs: legs,
			ProbChart: 0.75, ProbTheoretical: 0.41}}
	return appstrategy.LiveIdeas{Spot: 41.5, QuotedAt: at, Date: s.Date, Items: []appstrategy.LiveIdea{{Suggestion: s,
		Priced: []realtime.LegPrice{{Ticker: "PETRA41", Live: true, QuotedAt: at}, {Ticker: "PETRA44", Kept: realtime.NoBid}}}}}, nil
}

func (f liveIdeas) Priced(ctx context.Context, user identity.Identity, share string) (appstrategy.LiveIdeas, error) {
	if share == "ITUB4" {
		return appstrategy.LiveIdeas{}, realtime.ErrNoLiveIdeas
	}
	return f.Execute(ctx, user, share)
}

type focus struct{ *fakeQuotes }

func (f focus) Mark(_ context.Context, user identity.Identity, ticker string) error {
	if realtime.IsOption(ticker) || !realtime.IsTicker(ticker) {
		return realtime.ErrInvalid
	}
	f.user, f.marked = user, ticker
	return nil
}

func (f focus) Read(_ context.Context, user identity.Identity) (apprealtime.Followed, error) {
	f.user = user
	return apprealtime.Followed{Shares: []string{"BOVA11"}, Options: []string{"BOVAA150", "BOVAM150W1"}}, nil
}

type followed struct{ *fakeQuotes }

func (f followed) Execute(_ context.Context, user identity.Identity, chain bool) (apprealtime.Followed, error) {
	f.user, f.chain = user, chain
	return apprealtime.Followed{Shares: []string{"PETR4"}, Options: []string{"PETRA359"}, Weekly: []string{"PETRL41W5"}}, nil
}

func quotesPush(at time.Time) string {
	return fmt.Sprintf(`{"source":"profit","quotes":[{"ticker":"PETRA359","last":7.75,"bid":7.66,"ask":7.71,"open":7.57,"high":7.75,
		"low":7.57,"previous_close":7.4,"trades":2,"volume":15500,"traded_at":"2026-12-28T13:13:45Z","quoted_at":%q},
		{"ticker":"PETR4","last":41.14,"bid":null,"ask":null,"quoted_at":%q}]}`, at.Format(time.RFC3339), at.Format(time.RFC3339))
}

func TestARealtimeKeySendsQuotesOfProfit(t *testing.T) {
	profit := app.Grant{KeyID: uuid.New(), Realtime: true, RequestsPerMinute: 100, Identity: identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}}
	write := app.Grant{KeyID: uuid.New(), MayWrite: true, MarketData: true, RequestsPerMinute: 100}
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	at := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	push := quotesPush(at)
	many := `{"source":"profit","quotes":[` + strings.Repeat(`{"ticker":"PETR4","quoted_at":"2026-12-28T15:00:00Z"},`, realtime.MaxQuotes) +
		`{"ticker":"PETR4","quoted_at":"2026-12-28T15:00:00Z"}]}`
	for name, tt := range map[string]struct {
		grant        *app.Grant
		method, path string
		body         string
		status       int
		code         string
	}{
		"push":                {&profit, "POST", "/realtime/quotes", push, 200, ""},
		"tickers":             {&profit, "GET", "/realtime/tickers?chain=true", "", 200, ""},
		"not its own quotes":  {&profit, "GET", "/realtime/quotes?tickers=PETR4", "", 403, "REALTIME_KEY"},
		"a write key":         {&write, "POST", "/realtime/quotes", push, 403, "REALTIME_KEY_REQUIRED"},
		"a session":           {nil, "POST", "/realtime/quotes", push, 403, "REALTIME_KEY_REQUIRED"},
		"quotes of a session": {nil, "GET", "/realtime/quotes?tickers=PETRA359,PETR4", "", 200, ""},
		"history":             {nil, "GET", "/realtime/quotes/PETRA359", "", 200, ""},
		"a family":            {nil, "GET", "/realtime/quotes?underlying=PETR4", "", 200, ""},
		"a live chain":        {nil, "GET", "/realtime/chain/PETR4?expiry=2027-01-15", "", 200, ""},
		"no live quote":       {nil, "GET", "/realtime/chain/VALE3", "", 409, "NO_LIVE_QUOTE"},
		"no such expiry":      {nil, "GET", "/realtime/chain/PETR4?expiry=2027-03-19", "", 400, "INVALID_PARAMETER"},
		"a bad expiry":        {nil, "GET", "/realtime/chain/PETR4?expiry=soon", "", 400, "INVALID_PARAMETER"},
		"a chain of a key":    {&profit, "GET", "/realtime/chain/PETR4", "", 403, "REALTIME_KEY"},
		"live ideas":          {nil, "POST", "/realtime/suggestions/PETR4", "", 200, ""},
		"ideas priced again":  {nil, "GET", "/realtime/ideas/PETR4", "", 200, ""},
		"no ideas kept":       {nil, "GET", "/realtime/ideas/ITUB4", "", 404, "NO_LIVE_IDEAS"},
		"no quote to price":   {nil, "GET", "/realtime/ideas/VALE3", "", 409, "NO_LIVE_QUOTE"},
		"priced idea, option": {nil, "GET", "/realtime/ideas/PETRA41", "", 400, "INVALID_PARAMETER"},
		"ideas of a key":      {&profit, "GET", "/realtime/ideas/PETR4", "", 403, "REALTIME_KEY"},
		"a focus":             {nil, "PUT", "/realtime/focus/BOVA11", "", 204, ""},
		"a focus on option":   {nil, "PUT", "/realtime/focus/BOVAA150", "", 400, "INVALID_PARAMETER"},
		"a focus of a key":    {&profit, "PUT", "/realtime/focus/BOVA11", "", 403, "REALTIME_KEY"},
		"the focus":           {&profit, "GET", "/realtime/focus", "", 200, ""},
		"fresh for a round":   {&profit, "POST", "/realtime/quotes", strings.Replace(push, `"ticker":"PETR4"`, `"ticker":"PETR4","fresh_for":600`, 1), 200, ""},
		"fresh for too long":  {&profit, "POST", "/realtime/quotes", strings.Replace(push, `"ticker":"PETR4"`, `"ticker":"PETR4","fresh_for":1201`, 1), 400, "VALIDATION_FAILED"},
		"fresh for too short": {&profit, "POST", "/realtime/quotes", strings.Replace(push, `"ticker":"PETR4"`, `"ticker":"PETR4","fresh_for":30`, 1), 400, "VALIDATION_FAILED"},
		"stats":               {nil, "GET", "/realtime/stats/PETR4", "", 200, ""},
		"previews":            {nil, "GET", "/realtime/signals", "", 200, ""},
		"previews of a key":   {&profit, "GET", "/realtime/signals", "", 403, "REALTIME_KEY"},
		"stats of an option":  {nil, "GET", "/realtime/stats/PETRA41", "", 400, "INVALID_PARAMETER"},
		"stats of a key":      {&profit, "GET", "/realtime/stats/PETR4", "", 403, "REALTIME_KEY"},
		"no live ideas":       {nil, "POST", "/realtime/suggestions/VALE3", "", 409, "NO_LIVE_QUOTE"},
		"ideas of an option":  {nil, "POST", "/realtime/suggestions/PETRA41", "", 400, "INVALID_PARAMETER"},
		"live ideas of a key": {&profit, "POST", "/realtime/suggestions/PETR4", "", 403, "REALTIME_KEY"},
		"an option family":    {nil, "GET", "/realtime/quotes?underlying=PETRA359", "", 400, "INVALID_PARAMETER"},
		"a bad family":        {nil, "GET", "/realtime/quotes?underlying=petr4", "", 400, "INVALID_PARAMETER"},
		"both ways":           {nil, "GET", "/realtime/quotes?underlying=PETR4&tickers=PETR4", "", 400, "INVALID_PARAMETER"},
		"history of a key":    {&write, "GET", "/realtime/quotes/PETRA359", "", 200, ""},
		"no tickers":          {nil, "GET", "/realtime/quotes", "", 400, "INVALID_PARAMETER"},
		"a bad ticker":        {nil, "GET", "/realtime/quotes?tickers=petr4", "", 400, "INVALID_PARAMETER"},
		"too many tickers":    {nil, "GET", "/realtime/quotes?tickers=" + strings.Repeat("PETR4,", 50) + "PETR4", "", 400, "INVALID_PARAMETER"},
		"a bad history":       {nil, "GET", "/realtime/quotes/BOVA", "", 400, "INVALID_PARAMETER"},
		"another source":      {&profit, "POST", "/realtime/quotes", strings.Replace(push, `"profit"`, `"mt5"`, 1), 400, "VALIDATION_FAILED"},
		"no quotes":           {&profit, "POST", "/realtime/quotes", `{"source":"profit","quotes":[]}`, 400, "VALIDATION_FAILED"},
		"too many quotes":     {&profit, "POST", "/realtime/quotes", many, 400, "VALIDATION_FAILED"},
		"unknown field":       {&profit, "POST", "/realtime/quotes", strings.Replace(push, `"source"`, `"user_id":"x","source"`, 1), 400, "MALFORMED_BODY"},
		"a negative bid":      {&profit, "POST", "/realtime/quotes", strings.Replace(push, `"bid":7.66`, `"bid":-1`, 1), 400, "VALIDATION_FAILED"},
		"a generic ticker":    {&profit, "POST", "/realtime/quotes", strings.Replace(push, `"PETR4"`, `"BOVA"`, 1), 400, "VALIDATION_FAILED"},
		"no time":             {&profit, "POST", "/realtime/quotes", `{"source":"profit","quotes":[{"ticker":"PETR4"}]}`, 400, "VALIDATION_FAILED"},
	} {
		t.Run(name, func(t *testing.T) {
			f, w := newFakes(), httptest.NewRecorder()
			r := jsonRequest(tt.method, "/api/v1"+tt.path, tt.body)
			if tt.grant != nil {
				f.account.grant = *tt.grant
				withKey(r)
			} else {
				withSession(r)
			}
			f.api(t).ServeHTTP(w, r)
			if w.Code != tt.status || tt.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tt.code+`"`) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s %s", p.Message, p.Reason, w.Body)
				}
			}
		})
	}
}

func TestQuotesComeFromTheKeyThirtyTimesAMinute(t *testing.T) {
	f := newFakes()
	profit := app.Grant{KeyID: uuid.New(), Realtime: true, RequestsPerMinute: 120, Identity: identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}}
	f.account.grant = profit
	api := f.api(t)
	at := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	for i := range 30 {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, withKey(jsonRequest("POST", "/api/v1/realtime/quotes", quotesPush(at))))
		if w.Code != 200 {
			t.Fatalf("push %d: %d %s", i, w.Code, w.Body)
		}
	}
	in := f.quotes.push
	q := in.Quotes[0]
	if in.User != f.user || in.KeyID != profit.KeyID || len(in.Quotes) != 2 || q.Ticker != "PETRA359" || *q.Bid != 7.66 || *q.Trades != 2 ||
		!q.TradedAt.Equal(time.Date(2026, 12, 28, 13, 13, 45, 0, time.UTC)) || !q.QuotedAt.Equal(at) || in.Quotes[1].Bid != nil ||
		in.Origin.ActorURI == "" {
		t.Fatalf("input %+v", in)
	}
	w := httptest.NewRecorder()
	api.ServeHTTP(w, withKey(jsonRequest("POST", "/api/v1/realtime/quotes", quotesPush(at))))
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Errorf("a 31st push in the minute: %d %s", w.Code, w.Body)
	}
	for err, want := range map[error]string{realtime.ErrInvalid: "400 INVALID_QUOTES", realtime.ErrBusy: "503 SERVICE_BUSY",
		&realtime.QuoteError{Index: 1, Field: "bid", Code: "INVALID_PRICE"}: `400 "field":"quotes[1].bid","code":"INVALID_PRICE"`} {
		other := newFakes()
		other.account.grant = profit
		other.quotes.pushErr = fmt.Errorf("wrapped: %w", err)
		w := httptest.NewRecorder()
		other.api(t).ServeHTTP(w, withKey(jsonRequest("POST", "/api/v1/realtime/quotes", quotesPush(at))))
		if got := fmt.Sprintf("%d", w.Code); !strings.HasPrefix(want, got) || !strings.Contains(w.Body.String(), want[4:]) {
			t.Errorf("%v: %d %s", err, w.Code, w.Body)
		}
		if err == realtime.ErrBusy && w.Header().Get("Retry-After") != "15" {
			t.Errorf("busy without Retry-After: %q", w.Header().Get("Retry-After"))
		}
	}
	// The chain comes only when asked.
	w = httptest.NewRecorder()
	f.account.grant = app.Grant{KeyID: uuid.New(), Realtime: true, RequestsPerMinute: 100, Identity: profit.Identity}
	api.ServeHTTP(w, withKey(jsonRequest("GET", "/api/v1/realtime/tickers", "")))
	if w.Code != 200 || f.quotes.chain || !strings.Contains(w.Body.String(), `"options":["PETRA359"]`) ||
		!strings.Contains(w.Body.String(), `"weekly":["PETRL41W5"]`) {
		t.Errorf("tickers: %d %s chain=%v", w.Code, w.Body, f.quotes.chain)
	}
}

func TestTheLatestQuotesAreReadForTheUser(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/realtime/quotes?tickers=PETRA359,PETR4,PETRA359", "")))
	if w.Code != 200 || f.quotes.user != f.user || len(f.quotes.asked) != 2 ||
		!strings.Contains(w.Body.String(), `"source":"profit"`) || !strings.Contains(w.Body.String(), `"spread":0.05`) {
		t.Errorf("got %d %s, asked %v", w.Code, w.Body, f.quotes.asked)
	}
}

func TestTheChainIsListedTwiceAMinuteAtMost(t *testing.T) {
	f := newFakes()
	f.account.grant = app.Grant{KeyID: uuid.New(), Realtime: true, RequestsPerMinute: 100, Identity: identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}}
	api := f.api(t)
	for i, want := range []int{200, 200, 429} {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, withKey(jsonRequest("GET", "/api/v1/realtime/tickers?chain=true", "")))
		if w.Code != want {
			t.Errorf("call %d: %d %s", i, w.Code, w.Body)
		}
	}
	// Without the chain the list stays cheap and unbounded but by the key.
	w := httptest.NewRecorder()
	api.ServeHTTP(w, withKey(jsonRequest("GET", "/api/v1/realtime/tickers", "")))
	if w.Code != 200 {
		t.Errorf("without the chain: %d", w.Code)
	}
}

func TestTheFamilyOfAShareIsReadForTheUserOfTheSession(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/realtime/quotes?underlying=PETR4", "")))
	if w.Code != 200 || f.quotes.user != f.user || !slices.Equal(f.quotes.asked, []string{"PETR4"}) ||
		!strings.Contains(w.Body.String(), `"ticker":"PETRA359"`) {
		t.Errorf("got %d %s, asked %v", w.Code, w.Body, f.quotes.asked)
	}
}

func TestLiveIdeasAreAskedSixTimesAMinuteAtMost(t *testing.T) {
	api := newFakes().api(t)
	for i, want := range []int{200, 200, 200, 200, 200, 200, 429} {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, withSession(jsonRequest("POST", "/api/v1/realtime/suggestions/PETR4", "")))
		if w.Code != want {
			t.Errorf("call %d: %d %s", i, w.Code, w.Body)
		}
	}
}

func TestAQuoteOfARoundIsFreshForItAndTellsUntilWhen(t *testing.T) {
	f := newFakes()
	f.account.grant = app.Grant{KeyID: uuid.New(), Realtime: true, RequestsPerMinute: 100, Identity: identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}}
	at := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withKey(jsonRequest("POST", "/api/v1/realtime/quotes",
		strings.Replace(quotesPush(at), `"ticker":"PETR4"`, `"ticker":"PETR4","fresh_for":600`, 1))))
	if w.Code != 200 || f.quotes.push.Quotes[1].FreshFor != 10*time.Minute || f.quotes.push.Quotes[0].FreshFor != 0 {
		t.Fatalf("got %d %s, %+v", w.Code, w.Body, f.quotes.push.Quotes)
	}
	w = httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/realtime/quotes?tickers=PETRA359", "")))
	if !strings.Contains(w.Body.String(), `"fresh_until":"2026-12-28T15:15:00Z"`) {
		t.Errorf("got %s", w.Body)
	}
}

func TestThePageMarksTheFocusForTheUserOfTheSession(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("PUT", "/api/v1/realtime/focus/BOVA11", "")))
	if w.Code != 204 || f.quotes.marked != "BOVA11" || f.quotes.user != f.user {
		t.Errorf("got %d %s, marked %q", w.Code, w.Body, f.quotes.marked)
	}
	f.account.grant = app.Grant{KeyID: uuid.New(), Realtime: true, RequestsPerMinute: 100, Identity: identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}}
	w = httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withKey(jsonRequest("GET", "/api/v1/realtime/focus", "")))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"shares":["BOVA11"]`) || !strings.Contains(w.Body.String(), `"BOVAM150W1"`) {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

func TestTheFocusAndThePricedIdeasAreReadThirtyTimesAMinuteAtMost(t *testing.T) {
	f := newFakes()
	api := f.api(t)
	for i := range 31 {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/realtime/ideas/PETR4", "")))
		if want := map[bool]int{true: 429, false: 200}[i == 30]; w.Code != want {
			t.Fatalf("priced ideas, call %d: %d", i, w.Code)
		}
	}
	f.account.grant = app.Grant{KeyID: uuid.New(), Realtime: true, RequestsPerMinute: 1000, Identity: identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}}
	for i := range 31 {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, withKey(jsonRequest("GET", "/api/v1/realtime/focus", "")))
		if want := map[bool]int{true: 429, false: 200}[i == 30]; w.Code != want {
			t.Fatalf("focus, call %d: %d", i, w.Code)
		}
	}
}

func TestALiveLegKeptAtTheCloseTellsWhy(t *testing.T) {
	w := httptest.NewRecorder()
	newFakes().api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/realtime/ideas/PETR4", "")))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `{"ticker":"PETRA44","priced":"close","kept":"no_bid"}`) {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}
