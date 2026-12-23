package httpapi_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	validator "github.com/pb33f/libopenapi-validator"

	appjournal "github.com/adirkuhn/b3core/application/journal"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

const entityID = "0198c0de-0000-7000-8000-000000000001"

// fakeDesk plays all use cases around suggestions and trades.
type fakeDesk struct {
	err        error
	user       identity.Identity
	suggest    appstrategy.SuggestInput
	evaluate   appstrategy.EvaluateInput
	save       appstrategy.SaveInput
	open       appjournal.OpenTradeInput
	close      appjournal.CloseTradeInput
	filter     strategy.Filter
	tradeState *bool
}

func sampleSuggestion() strategy.Suggestion {
	return strategy.Suggestion{ID: uuid.New(), Date: friday, Status: strategy.Open, CreatedAt: time.Now(),
		Key: strategy.Key{Underlying: "ABCD4", Structure: strategy.LongStraddle, Regime: chart.Range, Bracket: strategy.Low, Season: strategy.YearEnd},
		Idea: strategy.Idea{Structure: strategy.LongStraddle, Expiry: january, ProbChart: 0.75, ProbTheoretical: 0.4, Levels: strategy.Levels{Entry: 40, TargetUpper: new(44.0)},
			Legs: strategy.Position{{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "ABCDA400", Strike: 40, Price: 2, Quantity: 1},
				{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "ABCDM400", Strike: 40, Price: 1.5, Quantity: 1}},
			Plan: &strategy.Plan{ExitBy: friday, MaxCost: new(0.25), TakeProfit: new(0.5), PartialAt: new(0.375),
				Trigger: chart.BollingerReentry, Protection: new(0.07), Danger: new(44.0), ProfitAtTarget: new(-1.2)},
			Returns: &strategy.Returns{Capital: 3.5, Max: 0.4, PerYear: new(2.1), CDIPeriod: 0.011, CDIShare: 36}},
		History: &strategy.History{Wins: 5, Cases: 20, Scope: strategy.AnySeason}}
}

func sampleTrade(closed bool) journal.Trade {
	t := journal.Trade{ID: uuid.New(), SuggestionID: uuid.New(), Underlying: "ABCD4", Structure: strategy.BullPutSpread, ExpiresOn: january,
		Quantity: 100, EntryPrice: -0.5, OpenedOn: friday, CreatedAt: time.Now()}
	if closed {
		t.Exit = &journal.Exit{Price: -0.2, Day: friday, Reason: journal.Target}
	}
	return t
}

type fakeSuggest struct{ *fakeDesk }

func (f fakeSuggest) Execute(_ context.Context, in appstrategy.SuggestInput) ([]strategy.Suggestion, error) {
	f.suggest = in
	return []strategy.Suggestion{sampleSuggestion()}, f.err
}

type fakeEvaluate struct{ *fakeDesk }

func (f fakeEvaluate) Execute(_ context.Context, in appstrategy.EvaluateInput) (appstrategy.Evaluation, error) {
	f.evaluate = in
	legs := strategy.Position{{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "ABCDA400", Strike: 40, Price: 2, Quantity: 100},
		{Side: strategy.Sell, Instrument: strategy.Stock, Ticker: "ABCD4", Price: 40, Quantity: 100}}
	e := appstrategy.Evaluation{Ticker: "ABCD4", Date: friday, Spot: 40, Expiry: january, Sessions: 19, Legs: legs,
		Evaluation: strategy.Evaluate(legs, nil, nil)}
	e.Greeks = &pricing.Greeks{Delta: -50, Gamma: 10, Theta: -2, Vega: 5}
	e.Probability = new(0.4)
	e.Returns = &strategy.Returns{Capital: 20, Max: 0.1, CDIPeriod: 0.01, CDIShare: 10}
	return e, f.err
}

type fakeHistory struct{ *fakeDesk }

func (f fakeHistory) Execute(_ context.Context, in appstrategy.EvaluateInput) (appstrategy.Symbol, error) {
	f.evaluate = in
	legs := strategy.Position{{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "ABCDA400", Strike: 40, Price: 2, Quantity: 1}}
	return appstrategy.Symbol{Ticker: "ABCD4", Units: 100, Legs: legs,
		Points: []strategy.SymbolPoint{{Date: friday, Value: -0.25, Spot: 40}}}, f.err
}

type fakeSave struct{ *fakeDesk }

func (f fakeSave) Execute(_ context.Context, in appstrategy.SaveInput) (appstrategy.Saved, error) {
	f.save = in
	s := sampleSuggestion()
	s.Key.Structure, s.Idea.Structure = strategy.Custom, strategy.Custom
	s.Legs = strategy.Position{{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDA400", Strike: 40, Price: 2, Quantity: 1}}
	return appstrategy.Saved{Suggestion: s, Units: 100}, f.err
}

type fakeIgnore struct{ *fakeDesk }

func (f fakeIgnore) Execute(_ context.Context, user identity.Identity, _ uuid.UUID, _ events.Origin) error {
	f.user = user
	return f.err
}

type fakeSuggestions struct{ *fakeDesk }

func (f fakeSuggestions) List(_ context.Context, user identity.Identity, filter strategy.Filter) ([]strategy.Suggestion, error) {
	f.user, f.filter = user, filter
	unknown := sampleSuggestion()
	unknown.History = nil
	unknown.Legs = unknown.Legs[:1]
	unknown.Legs = append(unknown.Legs, strategy.Leg{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDA440", Strike: 44, Price: 0.5, Quantity: 1})
	return []strategy.Suggestion{unknown, sampleSuggestion(), twoExpiries()}, f.err
}

// twoExpiries has seven legs, one of which expires later.
func twoExpiries() strategy.Suggestion {
	s := sampleSuggestion()
	s.Key.Structure, s.Idea.Structure = strategy.Hexabox, strategy.Hexabox
	s.Legs = nil
	for i := range 6 {
		s.Legs = append(s.Legs, strategy.Leg{Side: strategy.Sell, Instrument: strategy.Put, Ticker: "ABCDX38", Strike: float64(30 + i), Price: 0.1, Quantity: 1})
	}
	s.Legs = append(s.Legs, strategy.Leg{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "ABCDY41", Strike: 41, Price: 2, Quantity: 7,
		Later: &strategy.Later{Expiry: march, Years: 0.1, Volatility: 0.3, Rate: 0.128}})
	return s
}
func (f fakeSuggestions) Find(_ context.Context, user identity.Identity, _ uuid.UUID) (strategy.Suggestion, error) {
	f.user = user
	return sampleSuggestion(), f.err
}

type fakeOpenTrade struct{ *fakeDesk }

func (f fakeOpenTrade) Execute(_ context.Context, in appjournal.OpenTradeInput) (journal.Trade, error) {
	f.open = in
	return sampleTrade(false), f.err
}

type fakeCloseTrade struct{ *fakeDesk }

func (f fakeCloseTrade) Execute(_ context.Context, in appjournal.CloseTradeInput) (journal.Trade, error) {
	f.close = in
	return sampleTrade(true), f.err
}

type fakeTrades struct{ *fakeDesk }

func (f fakeTrades) List(_ context.Context, user identity.Identity, filter journal.Filter) ([]journal.Trade, error) {
	f.user, f.tradeState = user, filter.Closed
	return []journal.Trade{sampleTrade(true), sampleTrade(false)}, f.err
}
func (f fakeTrades) Find(_ context.Context, user identity.Identity, _ uuid.UUID) (journal.Trade, error) {
	f.user = user
	return sampleTrade(false), f.err
}
func (f fakeTrades) Summary(_ context.Context, user identity.Identity) (journal.Summary, error) {
	f.user = user
	return journal.Summary{Executed: 2, Ignored: 1, Results: []journal.Result{{Structure: strategy.Collar, Trades: 2, Wins: 1, Profit: -3.5}}}, f.err
}

const (
	order = `{"legs":[{"side":"buy","ticker":"ABCDA400","quantity":100},{"side":"sell","ticker":"ABCD4","quantity":100}]}`
	entry = `{"quantity":100,"price":-0.5,"day":"2026-12-18","notes":"x"}`
	exit  = `{"price":-0.2,"day":"2026-12-18","reason":"target"}`
)

func TestStrategyResponsesMatchTheContract(t *testing.T) {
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
		{"POST", "/assets/ABCD4/suggestions", "", nil, 200, ""},
		{"POST", "/assets/ABCD4/suggestions", "", market.ErrAssetNotFound, 404, "NOT_FOUND"},
		{"POST", "/assets/ABCD4/suggestions", "", market.ErrOutdatedPrices, 409, "OUTDATED_PRICES"},
		{"POST", "/assets/ABCD4/strategies/evaluate", order, market.ErrOutdatedPrices, 409, "OUTDATED_PRICES"},
		{"POST", "/assets/ABCD4/strategies", order, market.ErrOutdatedPrices, 409, "OUTDATED_PRICES"},
		{"POST", "/assets/abcd4/suggestions", "", nil, 400, "INVALID_PARAMETER"},
		{"POST", "/assets/ABCD4/strategies/evaluate", order, nil, 200, ""},
		{"POST", "/assets/ABCD4/strategies/evaluate", order, strategy.ErrInvalidLegs, 400, "INVALID_LEGS"},
		{"POST", "/assets/ABCD4/strategies/evaluate", order, strategy.ErrMixedExpiries, 400, "MIXED_EXPIRIES"},
		{"POST", "/assets/ABCD4/strategies/evaluate", order, market.ErrAssetNotFound, 404, "NOT_FOUND"},
		{"POST", "/assets/ABCD4/strategies/evaluate", `{"legs":[]}`, nil, 400, "VALIDATION_FAILED"},
		{"POST", "/assets/ABCD4/strategies/evaluate", `{"legs":[{"side":"buy","ticker":"ABCDA400","quantity":0}]}`, nil, 400, "VALIDATION_FAILED"},
		{"POST", "/assets/ABCD4/strategies/evaluate", `{"legs":[{"side":"hold","ticker":"ABCDA400","quantity":1}]}`, nil, 400, "VALIDATION_FAILED"},
		{"POST", "/assets/ABCD4/strategies/evaluate", `{"legs":[{"side":"buy","ticker":"abc","quantity":1}]}`, nil, 400, "VALIDATION_FAILED"},
		{"POST", "/assets/ABCD4/strategies/evaluate", `{"legs":[{"side":"buy","ticker":"ABCDA400","quantity":1,"price":1}]}`, nil, 400, "MALFORMED_BODY"},
		{"POST", "/assets/abcd4/strategies/evaluate", order, nil, 400, "INVALID_PARAMETER"},
		{"POST", "/assets/ABCD4/strategies/history", order, nil, 200, ""},
		{"POST", "/assets/ABCD4/strategies/history", order, strategy.ErrMixedExpiries, 400, "MIXED_EXPIRIES"},
		{"POST", "/assets/ABCD4/strategies/history", order, market.ErrAssetNotFound, 404, "NOT_FOUND"},
		{"POST", "/assets/ABCD4/strategies/history", `{"legs":[]}`, nil, 400, "VALIDATION_FAILED"},
		{"POST", "/assets/ABCD4/strategies", order, nil, 201, ""},
		{"POST", "/assets/ABCD4/strategies", order, strategy.ErrNoChart, 409, "TOO_LITTLE_HISTORY"},
		{"POST", "/assets/ABCD4/strategies", order, strategy.ErrInvalidLegs, 400, "INVALID_LEGS"},
		{"POST", "/assets/ABCD4/strategies", order, strategy.ErrTooManyStrategies, 409, "TOO_MANY_STRATEGIES"},
		{"POST", "/assets/ABCD4/strategies", `{"legs":[]}`, nil, 400, "VALIDATION_FAILED"},
		{"GET", "/suggestions?limit=1&status=open", "", nil, 200, ""},
		{"GET", "/suggestions?limit=5", "", nil, 200, ""},
		{"GET", "/suggestions?status=x", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/suggestions?cursor=x", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/suggestions/" + entityID, "", nil, 200, ""},
		{"GET", "/suggestions/" + entityID, "", strategy.ErrNotFound, 404, "NOT_FOUND"},
		{"GET", "/suggestions/x", "", nil, 400, "INVALID_PARAMETER"},
		{"POST", "/suggestions/" + entityID + "/ignore", "", nil, 204, ""},
		{"POST", "/suggestions/" + entityID + "/ignore", "", strategy.ErrNotOpen, 409, "ALREADY_DECIDED"},
		{"POST", "/suggestions/" + entityID + "/trade", entry, nil, 201, ""},
		{"POST", "/suggestions/" + entityID + "/trade", entry, strategy.ErrNotOpen, 409, "ALREADY_DECIDED"},
		{"POST", "/suggestions/" + entityID + "/trade", entry, journal.ErrInvalidDay, 400, "VALIDATION_FAILED"},
		{"POST", "/suggestions/" + entityID + "/trade", `{"quantity":0,"price":1,"day":"2026-12-18"}`, nil, 400, "VALIDATION_FAILED"},
		{"POST", "/suggestions/" + entityID + "/trade", `{"quantity":1,"day":"2026-12-18"}`, nil, 400, "VALIDATION_FAILED"},
		{"POST", "/suggestions/" + entityID + "/trade", `{"quantity":1,"price":1,"day":"2026-12-18","user_id":"x"}`, nil, 400, "MALFORMED_BODY"},
		{"GET", "/trades?state=closed", "", nil, 200, ""},
		{"GET", "/trades?state=x", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/trades/summary", "", nil, 200, ""},
		{"GET", "/trades/" + entityID, "", nil, 200, ""},
		{"GET", "/trades/" + entityID, "", journal.ErrNotFound, 404, "NOT_FOUND"},
		{"POST", "/trades/" + entityID + "/close", exit, nil, 200, ""},
		{"POST", "/trades/" + entityID + "/close", exit, journal.ErrClosed, 409, "ALREADY_CLOSED"},
		{"POST", "/trades/" + entityID + "/close", `{"price":1,"day":"2026-12-18","reason":"x"}`, nil, 400, "VALIDATION_FAILED"},
		{"GET", "/trades", "", errors.New("secret cause"), 500, "INTERNAL_ERROR"},
	} {
		t.Run(tt.method+" "+tt.path+" "+tt.code, func(t *testing.T) {
			for _, login := range []bool{true, false} {
				f := newFakes()
				f.desk.err = tt.err
				r := jsonRequest(tt.method, "/api/v1"+tt.path, tt.body)
				want := tt.status
				if login {
					withSession(r)
				} else {
					want = 401
				}
				w := httptest.NewRecorder()
				f.api(t).ServeHTTP(w, r)
				if w.Code != want || login && !strings.Contains(w.Body.String(), tt.code) || strings.Contains(w.Body.String(), "secret") {
					t.Fatalf("login %v: got %d %s, want %d %s", login, w.Code, w.Body, want, tt.code)
				}
				if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
					for _, p := range problems {
						t.Errorf("%s: %s %s", p.Message, p.Reason, w.Body)
						for _, e := range p.SchemaValidationErrors {
							t.Errorf("  %s at %s", e.Reason, e.FieldPath)
						}
					}
				}
			}
		})
	}
}

func TestStrategyInputsComeFromSessionAndBody(t *testing.T) {
	f := newFakes()
	do := func(method, path, body string) string {
		w := httptest.NewRecorder()
		f.api(t).ServeHTTP(w, withSession(jsonRequest(method, "/api/v1"+path, body)))
		return w.Body.String()
	}
	do("POST", "/assets/ABCD4/suggestions", "")
	user := f.desk.suggest.User
	if user.UserID == uuid.Nil || user.TenantID == uuid.Nil || f.desk.suggest.Ticker != "ABCD4" || f.desk.suggest.Origin.ActorURI != identity.URI(user.UserID) {
		t.Errorf("suggest = %+v", f.desk.suggest)
	}
	do("POST", "/assets/ABCD4/strategies/evaluate", order)
	want := []strategy.Order{{Side: strategy.Buy, Ticker: "ABCDA400", Quantity: 100}, {Side: strategy.Sell, Ticker: "ABCD4", Quantity: 100}}
	if e := f.desk.evaluate; e.User != user || e.Ticker != "ABCD4" || !slices.Equal(e.Orders, want) {
		t.Errorf("evaluate = %+v", e)
	}
	do("POST", "/assets/ABCD4/strategies", order)
	if s := f.desk.save; s.User != user || s.Ticker != "ABCD4" || !slices.Equal(s.Orders, want) || s.Origin.ActorURI != identity.URI(user.UserID) {
		t.Errorf("save = %+v", s)
	}
	do("POST", "/suggestions/"+entityID+"/trade", entry)
	if o := f.desk.open; o.User != user || o.SuggestionID.String() != entityID || o.Entry != (journal.Entry{Quantity: 100, Price: -0.5, Day: friday, Notes: "x"}) {
		t.Errorf("open = %+v", o)
	}
	do("POST", "/trades/"+entityID+"/close", exit)
	if c := f.desk.close; c.User != user || c.TradeID.String() != entityID || c.Exit != (journal.Exit{Price: -0.2, Day: friday, Reason: journal.Target}) {
		t.Errorf("close = %+v", c)
	}
	body := do("GET", "/suggestions?limit=1&status=open&cursor="+entityID, "")
	if f.desk.user != user || f.desk.filter.Limit != 2 || f.desk.filter.Status != strategy.Open || f.desk.filter.Before.UUID.String() != entityID ||
		!strings.Contains(body, "next_cursor") || !strings.Contains(body, `"max_profit":2.5`) || strings.Contains(body, "prob_historical") {
		t.Errorf("filter = %+v, body = %s", f.desk.filter, body)
	}
	// A leg that expires later says when, and the curve describes the result.
	if body := do("GET", "/suggestions?limit=5", ""); !strings.Contains(body, `"expiry":"2027-03-19"`) ||
		strings.Count(body, `"payoff":[{"price":`) != 1 {
		t.Errorf("two expiries: %s", body)
	}
	if body := do("GET", "/suggestions/"+entityID, ""); strings.Contains(body, "max_profit") || !strings.Contains(body, `"rate":0.25`) {
		t.Errorf("a straddle has no limit: %s", body)
	}
	if body := do("GET", "/trades?state=open", ""); f.desk.tradeState == nil || *f.desk.tradeState || !strings.Contains(body, `"profit":30`) {
		t.Errorf("trades = %s", body)
	}
}
