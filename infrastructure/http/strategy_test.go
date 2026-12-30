package httpapi_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	validator "github.com/pb33f/libopenapi-validator"

	appjournal "github.com/adirkuhn/b3core/application/journal"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/calendar"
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
	exit       appstrategy.SimulateExitInput
	unpriced   bool
	save       appstrategy.SaveInput
	open       appjournal.OpenTradeInput
	close      appjournal.CloseTradeInput
	adjust     appjournal.AdjustTradeInput
	plan       appjournal.PlanTradeInput
	closeLeg   appjournal.CloseLegInput
	reopen     appjournal.ReopenLegInput
	backtest   appstrategy.BacktestInput
	history    appstrategy.HistoryInput
	rates      appstrategy.RateTradesInput
	far        appstrategy.FarPutsInput
	filter     strategy.Filter
	ideas      strategy.IdeaFilter
	tradeState *bool
}

func sampleSuggestion() strategy.Suggestion {
	return strategy.Suggestion{ID: uuid.New(), Date: friday, Status: strategy.Open, CreatedAt: time.Now(),
		Key: strategy.Key{Underlying: "ABCD4", Structure: strategy.LongStraddle, Regime: chart.Range, Bracket: strategy.Low, Season: strategy.YearEnd},
		Idea: strategy.Idea{Structure: strategy.LongStraddle, Expiry: january, ProbChart: 0.75, ProbTheoretical: 0.4, Levels: strategy.Levels{Entry: 40, TargetUpper: new(44.0)},
			Legs: strategy.Position{{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "ABCDA400", Strike: 40, Price: 2, Quantity: 1},
				{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "ABCDM400", Strike: 40, Price: 1.5, Quantity: 1}},
			Plan: &strategy.Plan{ExitBy: friday, MaxCost: new(0.25), TakeProfit: new(0.5), PartialAt: new(0.375),
				Trigger: chart.BollingerReentry, Protection: new(0.07), Danger: new(44.0), ProfitAtTarget: new(-1.2),
				TypicalMove: new(0.08), PricedMove: new(0.0875)},
			Returns: &strategy.Returns{Capital: 3.5, Max: 0.4, PerYear: new(2.1), CDIPeriod: 0.011, CDIShare: 36}},
		History: &strategy.History{Wins: 5, Cases: 20, Scope: strategy.AnySeason},
		Outlook: &strategy.Outlook{Aim: strategy.AimMove, Fit: strategy.FitAgainst, Reason: chart.Unconfirmed,
			Trigger: &strategy.Trigger{Kind: strategy.ConfirmAbove, Price: 41.21, Wins: 14, Cases: 29},
			Evidence: &strategy.Evidence{Close: 40, Price: 40.5, Regime: chart.Uptrend, Score: 0.5, Support: 38, Resistance: 43,
				Conditions: []chart.Condition{{Name: chart.AboveTheAverage, Met: true, Value: 40.5, Limit: 39}},
				Checks:     []chart.Check{{Name: "beyond_sma20", Supports: true}}, Indicators: chart.Indicators{SMA20: new(39.0)},
				Watch: &chart.Watch{Confirm: 41.21, Target: 43, RSI: 58}}}}
}

func sampleTrade(closed bool) journal.Trade {
	t := journal.Trade{ID: uuid.New(), SuggestionID: uuid.New(), Underlying: "ABCD4", Structure: strategy.BullPutSpread, ExpiresOn: january,
		Quantity: 100, EntryPrice: -0.5, OpenedOn: friday, CreatedAt: time.Now()}
	if closed {
		t.Exit = &journal.Exit{Price: -0.2, Day: friday, Reason: journal.Target}
	}
	return t
}

// legTrade is a bull put spread entered leg by leg, with its bought put
// closed and its sold put marked.
func legTrade() appjournal.Marked {
	t := sampleTrade(false)
	t.EntryPrice = -0.8
	t.Legs = []journal.Leg{
		{Position: 1, Side: strategy.Sell, Instrument: strategy.Put, Ticker: "ABCDM300", Strike: 30, Expiry: january, Quantity: 100, Entry: 12500},
		{Position: 2, Side: strategy.Buy, Instrument: strategy.Put, Ticker: "ABCDM280", Strike: 28, Expiry: january, Quantity: 100, Entry: 4500,
			Exit: &journal.LegExit{Price: 1000, Day: friday}},
	}
	return appjournal.Marked{Trade: t, Marks: map[journal.Contract]journal.Mark{{Ticker: "ABCDM300", Expiry: january}: {Price: 9000, Day: friday}}}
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

type fakeExit struct{ *fakeDesk }

func (f fakeExit) Execute(_ context.Context, in appstrategy.SimulateExitInput) (appstrategy.ExitSimulation, error) {
	f.exit = in
	if f.unpriced {
		return appstrategy.ExitSimulation{Days: []time.Time{friday}, Unpriced: []int{0}}, f.err
	}
	return appstrategy.ExitSimulation{Days: []time.Time{friday, january},
		Points: []strategy.ExitPoint{{Price: 40, Values: []float64{2.12345678, 40}, Profit: -0.12345678, AtExpiry: -2, Fees: 0.005}}}, f.err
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

type fakeIdeas struct{ *fakeDesk }

func (f fakeIdeas) Execute(_ context.Context, filter strategy.IdeaFilter) ([]strategy.Scenario, int, error) {
	f.ideas = filter
	s := sampleSuggestion()
	return []strategy.Scenario{{Key: s.Key, Date: s.Date, Expiry: s.Expiry, Legs: s.Legs, Idea: &s.Idea}}, 3, f.err
}

func TestMarketIdeasPage(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/ideas?structure=long_straddle&ticker=ABCD4&cursor=1&limit=1", "")))
	if w.Code != 200 {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if f.desk.ideas != (strategy.IdeaFilter{Structure: strategy.LongStraddle, Underlying: "ABCD4", Odds: strategy.ByTheoretical, Offset: 1, Limit: 1}) {
		t.Errorf("filter = %+v", f.desk.ideas)
	}
	body := w.Body.String()
	for _, want := range []string{`"total":3`, `"next_cursor":"2"`, `"structure":"long_straddle"`, `"prob_theoretical":0.4`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
	if strings.Contains(body, `"id"`) || strings.Contains(body, `"status"`) || strings.Contains(body, `"prob_historical"`) {
		t.Errorf("an idea of the market belongs to nobody: %s", body)
	}
	w = httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/ideas?sort=chart", "")))
	if w.Code != 200 || f.desk.ideas.Odds != strategy.ByChart {
		t.Errorf("by chart: %d %+v", w.Code, f.desk.ideas)
	}
	// The ideas of the market have no history of their own.
	w = httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/ideas?sort=historical", "")))
	if w.Code != 400 {
		t.Errorf("by history: got %d", w.Code)
	}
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

type fakeBacktest struct{ *fakeDesk }

func (f fakeBacktest) Execute(_ context.Context, in appstrategy.BacktestInput) (appstrategy.Backtested, error) {
	f.backtest = in
	idea := sampleSuggestion().Idea
	series := []strategy.SymbolPoint{{Date: friday, Value: 3.5, Spot: 40}, {Date: january, Value: 4.1, Spot: 44}}
	run := strategy.Run{Entry: 40, Exit: strategy.Leaving{Settlement: strategy.Settlement{Date: january, Value: 4.1, Profit: 0.6,
		Spot: 44, Legs: []float64{4.1, 0}, Untraded: []bool{false, true}, Dividends: 0.8}, Reason: strategy.ExitTarget}, Capital: new(3.5), Series: series}
	held := run
	held.Hold, held.Exit.Reason = &strategy.Settlement{Date: january, Value: 4, Profit: 0.5, Spot: 44, Legs: []float64{4, 0}}, strategy.ExitExpiry
	held.Capital = nil
	return appstrategy.Backtested{Ticker: in.Ticker, Date: friday, Spot: 40, Until: &january,
		Ideas: []appstrategy.Tested{{Idea: idea, Run: run}, {Idea: idea, Run: held}}}, f.err
}

type fakeBacktestHistory struct{ *fakeDesk }

func (f fakeBacktestHistory) Execute(_ context.Context, in appstrategy.HistoryInput) (appstrategy.History, error) {
	f.history = in
	b, _ := fakeBacktest{f.fakeDesk}.Execute(context.Background(), appstrategy.BacktestInput{Ticker: in.Ticker})
	runs := []strategy.Run{b.Ideas[0].Run, b.Ideas[1].Run}
	return appstrategy.History{Ticker: in.Ticker, Structure: in.Structure, From: &friday, To: &january, Step: 5, Sessions: 2,
		Entries: []appstrategy.Entry{{Date: friday, Ideas: b.Ideas}}, Tally: strategy.TallyOf(runs)}, f.err
}

type fakeAdjust struct{ *fakeDesk }

func (f fakeAdjust) Execute(_ context.Context, in appjournal.AdjustTradeInput) (journal.Trade, error) {
	f.adjust = in
	return legTrade().Trade, f.err
}

type fakePlan struct{ *fakeDesk }

func (f fakePlan) Execute(_ context.Context, in appjournal.PlanTradeInput) (journal.Trade, error) {
	f.plan = in
	t := legTrade().Trade
	t.Plan = &journal.Plan{StopLoss: new(500.0), ManageAt: new(29.0), ManageFrom: new(31.0), UpdatedAt: time.Now()}
	return t, f.err
}

type fakeCloseLeg struct{ *fakeDesk }

func (f fakeCloseLeg) Execute(_ context.Context, in appjournal.CloseLegInput) (journal.Trade, error) {
	f.closeLeg = in
	return legTrade().Trade, f.err
}

type fakeReopen struct{ *fakeDesk }

func (f fakeReopen) Execute(_ context.Context, in appjournal.ReopenLegInput) (journal.Trade, error) {
	f.reopen = in
	return legTrade().Trade, f.err
}

type fakeTrades struct{ *fakeDesk }

func (f fakeTrades) List(_ context.Context, user identity.Identity, filter journal.Filter) ([]appjournal.Marked, error) {
	f.user, f.tradeState = user, filter.Closed
	return []appjournal.Marked{{Trade: sampleTrade(true)}, {Trade: sampleTrade(false)}, legTrade()}, f.err
}
func (f fakeTrades) Find(_ context.Context, user identity.Identity, _ uuid.UUID) (appjournal.Marked, error) {
	f.user = user
	return legTrade(), f.err
}
func (f fakeTrades) Summary(_ context.Context, user identity.Identity) (journal.Summary, error) {
	f.user = user
	return journal.Summary{Executed: 2, Ignored: 1, Results: []journal.Result{{Structure: strategy.Collar, Trades: 2, Wins: 1, Profit: -3.5}}}, f.err
}

const (
	order = `{"legs":[{"side":"buy","ticker":"ABCDA400","quantity":100},{"side":"sell","ticker":"ABCD4","quantity":100}]}`
	entry = `{"quantity":100,"price":-0.5,"day":"2026-12-18","notes":"x"}`
	exit  = `{"price":-0.2,"day":"2026-12-18","reason":"target"}`
	// legEntry enters a bull put spread leg by leg.
	legEntry = `{"quantity":100,"day":"2026-12-18","legs":[{"ticker":"ABCDM300","side":"sell","quantity":100,"price":1.25},` +
		`{"ticker":"ABCDM280","side":"buy","quantity":100,"price":0.45}]}`
	adjustment = `{"quantity":100,"day":"2026-12-18","notes":"y","legs":[{"quantity":200,"price":1.3},{"quantity":200,"price":0.4}]}`
	legExit    = `{"price":0.1,"day":"2026-12-18","reason":"stop"}`
	exitBody   = `{"structure":"long_straddle","spot":40,"date":"2026-12-18","day":"2026-12-18","expiry":"2027-01-15","legs":[` +
		`{"side":"buy","instrument":"call","strike":40,"price":2,"quantity":1,"expiry":"2027-03-19"},{"side":"sell","instrument":"stock","price":40,"quantity":1}]}`
	plan = `{"stop_loss":500,"take_profit":300,"manage_at":29.5}`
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
		{"GET", "/ideas?structure=iron_condor&limit=5", "", nil, 200, ""},
		{"GET", "/ideas?structure=custom", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/ideas?structure=DROP", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/ideas?ticker=abc", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/ideas?cursor=-1", "", nil, 400, "INVALID_PARAMETER"},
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
		{"POST", "/strategies/simulate", exitBody, nil, 200, ""},
		{"POST", "/strategies/simulate", exitBody, strategy.ErrInvalidExit, 400, "INVALID_EXIT"},
		{"POST", "/strategies/simulate", exitBody, strategy.ErrInvalidLegs, 400, "INVALID_LEGS"},
		{"POST", "/strategies/simulate", exitBody, market.ErrNoRate, 400, "NO_RATE"},
		{"POST", "/strategies/simulate", strings.Replace(exitBody, `"spot":40`, `"spot":0`, 1), nil, 400, "VALIDATION_FAILED"},
		{"POST", "/strategies/simulate", strings.Replace(exitBody, `2026-12-18`, `18/12/2026`, 1), nil, 400, "VALIDATION_FAILED"},
		{"POST", "/strategies/simulate", strings.Replace(exitBody, `"buy"`, `"hold"`, 1), nil, 400, "VALIDATION_FAILED"},
		{"POST", "/strategies/simulate", strings.Replace(exitBody, `"call"`, `"future"`, 1), nil, 400, "VALIDATION_FAILED"},
		{"POST", "/strategies/simulate", strings.Replace(exitBody, `"quantity":1`, `"quantity":0`, 1), nil, 400, "VALIDATION_FAILED"},
		{"POST", "/strategies/simulate", strings.Replace(exitBody, `long_straddle`, `DROP TABLE`, 1), nil, 400, "VALIDATION_FAILED"},
		{"POST", "/strategies/simulate", strings.Replace(exitBody, `"spot"`, `"tenant_id":"x","spot"`, 1), nil, 400, "MALFORMED_BODY"},
		{"POST", "/strategies/simulate", `{"structure":"collar","spot":40,"date":"2026-12-18","day":"2026-12-18","expiry":"2027-01-15","legs":[]}`, nil, 400, "VALIDATION_FAILED"},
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
		{"GET", "/assets/ABCD4/backtest?date=2026-12-18", "", nil, 200, ""},
		{"GET", "/assets/ABCD4/backtest?date=2026-12-18", "", strategy.ErrNoLaterSessions, 400, "NO_LATER_SESSIONS"},
		{"GET", "/assets/ABCD4/backtest?date=2026-12-18", "", market.ErrAssetNotFound, 404, "NOT_FOUND"},
		{"GET", "/assets/ABCD4/backtest", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/assets/ABCD4/backtest/history?structure=bull_put_spread", "", nil, 200, ""},
		{"GET", "/assets/ABCD4/backtest/history?structure=bull_put_spread", "", market.ErrAssetNotFound, 404, "NOT_FOUND"},
		{"GET", "/assets/ABCD4/backtest/history?structure=custom", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/assets/ABCD4/backtest/history", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/assets/ABCD4/backtest?date=x", "", nil, 400, "INVALID_PARAMETER"},
		{"POST", "/suggestions/" + entityID + "/trade", legEntry, nil, 201, ""},
		{"POST", "/suggestions/" + entityID + "/trade", legEntry, journal.ErrInvalidLegs, 400, "INVALID_LEGS"},
		{"POST", "/suggestions/" + entityID + "/trade", `{"quantity":1,"day":"2026-12-18","legs":[{"ticker":"ABCDM300","side":"sell","quantity":1,"price":-1}]}`, nil, 400, "VALIDATION_FAILED"},
		{"PUT", "/trades/" + entityID, adjustment, nil, 200, ""},
		{"PUT", "/trades/" + entityID, adjustment, journal.ErrClosed, 409, "ALREADY_CLOSED"},
		{"PUT", "/trades/" + entityID, adjustment, journal.ErrNotFound, 404, "NOT_FOUND"},
		{"PUT", "/trades/" + entityID, `{"quantity":1,"day":"2026-12-18"}`, nil, 400, "VALIDATION_FAILED"},
		{"PUT", "/trades/" + entityID + "/plan", plan, nil, 200, ""},
		{"PUT", "/trades/" + entityID + "/plan", `{}`, nil, 200, ""},
		{"PUT", "/trades/" + entityID + "/plan", plan, journal.ErrStopRequired, 400, "STOP_REQUIRED"},
		{"PUT", "/trades/" + entityID + "/plan", plan, journal.ErrNoManage, 400, "NOT_MANAGED"},
		{"PUT", "/trades/" + entityID + "/plan", plan, journal.ErrInvalidPlan, 400, "VALIDATION_FAILED"},
		{"PUT", "/trades/" + entityID + "/plan", plan, journal.ErrClosed, 409, "ALREADY_CLOSED"},
		{"PUT", "/trades/" + entityID + "/plan", plan, journal.ErrNotFound, 404, "NOT_FOUND"},
		{"PUT", "/trades/" + entityID + "/plan", `{"stop_loss":-1}`, nil, 400, "VALIDATION_FAILED"},
		{"PUT", "/trades/" + entityID + "/plan", `{"stop_loss":1,"x":1}`, nil, 400, "MALFORMED_BODY"},
		{"POST", "/trades/" + entityID + "/legs/2/exit", legExit, nil, 200, ""},
		{"POST", "/trades/" + entityID + "/legs/2/exit", `{"dust":true}`, nil, 200, ""},
		{"POST", "/trades/" + entityID + "/legs/2/exit", `{"dust":true}`, journal.ErrInvalidDay, 400, "VALIDATION_FAILED"},
		{"POST", "/trades/" + entityID + "/legs/2/exit", legExit, journal.ErrLegClosed, 409, "ALREADY_CLOSED"},
		{"POST", "/trades/" + entityID + "/legs/8/exit", legExit, journal.ErrLegNotFound, 404, "NOT_FOUND"},
		{"POST", "/trades/" + entityID + "/legs/x/exit", legExit, nil, 400, "INVALID_PARAMETER"},
		{"POST", "/trades/" + entityID + "/legs/9/exit", legExit, nil, 400, "INVALID_PARAMETER"},
		{"POST", "/trades/" + entityID + "/legs/2/exit", `{"day":"2026-12-18"}`, nil, 400, "VALIDATION_FAILED"},
		{"POST", "/trades/" + entityID + "/close", exit, journal.ErrHasLegs, 409, "CLOSED_BY_LEG"},
		{"DELETE", "/trades/" + entityID + "/legs/2/exit", "", nil, 200, ""},
		{"DELETE", "/trades/" + entityID + "/legs/1/exit", "", journal.ErrLegOpen, 409, "LEG_OPEN"},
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
	simulated := do("POST", "/strategies/simulate", exitBody)
	wantExit := appstrategy.SimulateExitInput{User: user, Structure: strategy.LongStraddle, Spot: 40, From: friday, Day: friday, Expiry: january,
		Legs: strategy.Position{{Side: strategy.Buy, Instrument: strategy.Call, Strike: 40, Price: 2, Quantity: 1, Later: &strategy.Later{Expiry: calendar.Date(2027, 3, 19)}},
			{Side: strategy.Sell, Instrument: strategy.Stock, Price: 40, Quantity: 1}}}
	if !reflect.DeepEqual(f.desk.exit, wantExit) {
		t.Errorf("exit = %+v", f.desk.exit)
	}
	if want := `{"days":["2026-12-18","2027-01-15"],"points":[{"price":40,"legs":[2.123457,40],"profit":-0.123457,"profit_at_expiry":-2,"fees":0.005}],"unpriced":[]}`; simulated != want {
		t.Errorf("simulation = %s", simulated)
	}
	f.desk.unpriced = true
	if body := do("POST", "/strategies/simulate", exitBody); body != `{"days":["2026-12-18"],"points":[],"unpriced":[0]}` {
		t.Errorf("a leg without a volatility = %s", body)
	}
	do("POST", "/assets/ABCD4/strategies", order)
	if s := f.desk.save; s.User != user || s.Ticker != "ABCD4" || !slices.Equal(s.Orders, want) || s.Origin.ActorURI != identity.URI(user.UserID) {
		t.Errorf("save = %+v", s)
	}
	do("POST", "/suggestions/"+entityID+"/trade", entry)
	if o := f.desk.open; o.User != user || o.SuggestionID.String() != entityID || !reflect.DeepEqual(o.Entry, journal.Entry{Quantity: 100, Price: -0.5, Day: friday, Notes: "x"}) {
		t.Errorf("open = %+v", o)
	}
	do("POST", "/suggestions/"+entityID+"/trade", legEntry)
	wantLegs := []journal.LegEntry{{Ticker: "ABCDM300", Side: strategy.Sell, Quantity: 100, Price: 12500}, {Ticker: "ABCDM280", Side: strategy.Buy, Quantity: 100, Price: 4500}}
	if o := f.desk.open; !reflect.DeepEqual(o.Entry.Legs, wantLegs) || o.Entry.Quantity != 100 {
		t.Errorf("open with legs = %+v", o)
	}
	do("PUT", "/trades/"+entityID, adjustment)
	wantAdjustment := journal.Adjustment{Quantity: 100, Day: friday, Notes: "y", Legs: []journal.LegAdjustment{{Quantity: 200, Price: 13000}, {Quantity: 200, Price: 4000}}}
	if a := f.desk.adjust; a.User != user || a.TradeID.String() != entityID || !reflect.DeepEqual(a.Adjustment, wantAdjustment) || a.Origin.ActorURI != identity.URI(user.UserID) {
		t.Errorf("adjust = %+v", a)
	}
	do("PUT", "/trades/"+entityID+"/plan", plan)
	wantPlan := journal.PlanInput{StopLoss: new(500.0), TakeProfit: new(300.0), ManageAt: new(29.5)}
	if p := f.desk.plan; p.User != user || p.TradeID.String() != entityID || !reflect.DeepEqual(p.Plan, wantPlan) || p.Origin.ActorURI != identity.URI(user.UserID) {
		t.Errorf("plan = %+v", p)
	}
	do("POST", "/trades/"+entityID+"/legs/2/exit", legExit)
	if c := f.desk.closeLeg; c.User != user || c.Position != 2 || c.Exit != (journal.LegExit{Price: 1000, Day: friday}) || c.Reason != journal.Stop {
		t.Errorf("close leg = %+v", c)
	}
	do("POST", "/trades/"+entityID+"/legs/1/exit", `{"dust":true}`)
	if c := f.desk.closeLeg; c.Position != 1 || !c.Exit.Dust || c.Reason != journal.Expiry {
		t.Errorf("dust = %+v", c)
	}
	do("DELETE", "/trades/"+entityID+"/legs/2/exit", "")
	if r := f.desk.reopen; r.User != user || r.Position != 2 || r.TradeID.String() != entityID {
		t.Errorf("reopen = %+v", r)
	}
	// Realised: 100 × (0.10 − 0.45) = −35. Open at the mark: −100 × (0.90 − 1.25) = 35.
	if body := do("GET", "/trades/"+entityID, ""); !strings.Contains(body, `"realised_profit":-35`) || !strings.Contains(body, `"open_profit":35`) ||
		!strings.Contains(body, `"last_price":0.9`) || !strings.Contains(body, `"exit_price":0.1`) {
		t.Errorf("trade with legs: %s", body)
	}
	do("POST", "/trades/"+entityID+"/close", exit)
	if c := f.desk.close; c.User != user || c.TradeID.String() != entityID || c.Exit != (journal.Exit{Price: -0.2, Day: friday, Reason: journal.Target}) {
		t.Errorf("close = %+v", c)
	}
	if body := do("GET", "/assets/ABCD4/backtest?date=2026-12-17", ""); f.desk.backtest.User != user || f.desk.backtest.Ticker != "ABCD4" ||
		!f.desk.backtest.Date.Equal(calendar.Date(2026, 12, 17)) || !strings.Contains(body, `"reason":"target"`) ||
		!strings.Contains(body, `"profit_share":`) || !strings.Contains(body, `"until":"2027-01-15"`) || strings.Count(body, `"hold":`) != 1 ||
		!strings.Contains(body, `"leg_prices":[4.1,0],"untraded_legs":[false,true],"dividends":0.8`) {
		t.Errorf("backtest %+v: %s", f.desk.backtest, body)
	}
	if body := do("GET", "/assets/ABCD4/backtest/history?structure=bull_put_spread", ""); f.desk.history.User != user ||
		f.desk.history.Ticker != "ABCD4" || f.desk.history.Structure != strategy.BullPutSpread || strings.Count(body, `"date":"2026-12-18","expiry"`) != 2 ||
		!strings.Contains(body, `"tally":{"runs":2,"wins":2,"open":0,"profit":1.2,"returns":1`) || !strings.Contains(body, `"from":"2026-12-18"`) ||
		!strings.Contains(body, `"spot":40,`) || !strings.Contains(body, `"spot":44,"leg_prices":[4,0]`) ||
		!strings.Contains(body, `"fates":["exercised","worthless"]`) {
		t.Errorf("history %+v: %s", f.desk.history, body)
	}
	body := do("GET", "/suggestions?limit=1&status=open&sort=newest&cursor="+entityID, "")
	if f.desk.user != user || f.desk.filter.Limit != 2 || f.desk.filter.Status != strategy.Open || f.desk.filter.Before.UUID.String() != entityID ||
		!strings.Contains(body, "next_cursor") || !strings.Contains(body, `"max_profit":2.5`) || strings.Contains(body, "prob_historical") {
		t.Errorf("filter = %+v, body = %s", f.desk.filter, body)
	}
	// By chance, the cursor is a position.
	if body := do("GET", "/suggestions?limit=1&sort=chart&cursor=2", ""); f.desk.filter.Odds != strategy.ByChart ||
		f.desk.filter.Offset != 2 || f.desk.filter.Limit != 2 || f.desk.filter.Before.Valid || !strings.Contains(body, `"next_cursor":"3"`) {
		t.Errorf("by chart = %+v, body = %s", f.desk.filter, body)
	}
	if do("GET", "/suggestions", ""); f.desk.filter.Odds != strategy.ByTheoretical || f.desk.filter.Offset != 0 {
		t.Errorf("default = %+v", f.desk.filter)
	}
	// A list by chance has no id for a cursor, and an order outside the list is refused.
	for _, query := range []string{"sort=chart&cursor=" + entityID, "sort=price", "sort=newest&cursor=2"} {
		w := httptest.NewRecorder()
		f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/suggestions?"+query, "")))
		if w.Code != 400 {
			t.Errorf("%s: got %d", query, w.Code)
		}
	}
	// A leg that expires later says when, and the curve describes the result.
	if body := do("GET", "/suggestions?limit=5", ""); !strings.Contains(body, `"expiry":"2027-03-19"`) ||
		strings.Count(body, `"payoff":[{"price":`) != 1 {
		t.Errorf("two expiries: %s", body)
	}
	if body := do("GET", "/suggestions/"+entityID, ""); !strings.Contains(body,
		`"outlook":{"aim":"move","fit":"against","reason":"unconfirmed","now":false,"trigger":{"kind":"confirm_above","price":41.21,"wins":14,"cases":29},"evidence":{"close":40,"price":40.5,"regime":"uptrend","score":0.5,"support":38,"resistance":43,`+
			`"conditions":[{"name":"price_above_average","met":true,"value":40.5,"limit":39}],"checks":[{"name":"beyond_sma20","supports":true}],`+
			`"indicators":{"sma20":39},"watch":{"confirm":41.21,"target":43,"projected":false,"pace":0,"turns":[],"rsi":58}}}`) {
		t.Errorf("outlook: %s", body)
	}
	if body := do("GET", "/suggestions/"+entityID, ""); strings.Contains(body, "max_profit") || !strings.Contains(body, `"rate":0.25`) {
		t.Errorf("a straddle has no limit: %s", body)
	}
	if body := do("GET", "/trades?state=open", ""); f.desk.tradeState == nil || *f.desk.tradeState || !strings.Contains(body, `"profit":30`) {
		t.Errorf("trades = %s", body)
	}
}

// TestASuggestionTellsTheMoveOfTheResults: what is bought before the results
// tells the move the share usually makes on them and the one the market prices.
func TestASuggestionTellsTheMoveOfTheResults(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("POST", "/api/v1/assets/ABCD4/suggestions", "")))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"typical_move":0.08,"priced_move":0.0875`) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}
