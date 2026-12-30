package strategy_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	appmarket "github.com/adirkuhn/b3core/application/market"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// liveQuotes is the Profit of the user.
type liveQuotes struct {
	quotes []realtime.Quote
	asked  identity.Identity
}

func (l *liveQuotes) Underlying(_ context.Context, user identity.Identity, _ string) ([]realtime.Quote, error) {
	l.asked = user
	return l.quotes, nil
}

// readOnly fails on any write: a preview stores nothing.
type readOnly struct{ strategy.Suggestions }

func (readOnly) Histories(context.Context, uuid.UUID, strategy.Key) ([]strategy.History, error) {
	return nil, nil
}

func liveNow() time.Time { return clock{}.Now() }

// fullAnalyser reads an uptrend with cheap options, which the engine answers
// with a bull call spread among others.
type fullAnalyser struct{}

func (fullAnalyser) Execute(_ context.Context, ticker string, _ time.Time) (appmarket.Analysis, error) {
	return appmarket.Analysis{Ticker: ticker, Date: session, Close: 40, Volatility: new(0.3), Calendar: calendar.ContextOf(session),
		VolatilityRank: &pricing.VolatilityRank{Value: 0.1, Percentile: 0.1, Sessions: 252},
		Chart:          &chart.Analysis{Regime: chart.Uptrend, Score: 0.75, Support: 39, Resistance: 43, Indicators: chart.Indicators{ATR: new(0.8)}}}, nil
}

// fullChain has calls and puts from 30 to 50 at 30% volatility in one expiry.
type fullChain struct{ marketData }

func (f *fullChain) OptionsOn(ctx context.Context, ticker string, date time.Time) ([]market.OptionQuote, error) {
	f.asked = append(f.asked, ticker)
	expiry := calendar.Date(2027, 1, 15)
	years := float64(calendar.SessionsBetween(session, expiry)) / 252
	var out []market.OptionQuote
	for strike := 30; strike <= 50; strike++ {
		for kind, letter := range map[pricing.Kind]string{pricing.Call: "A", pricing.Put: "M"} {
			model := pricing.Option{Kind: kind, Spot: 40, Strike: float64(strike), Years: years, Rate: pricing.ContinuousRate(0.15)}
			out = append(out, market.OptionQuote{Ticker: fmt.Sprintf("ABCD%s%d", letter, strike), Underlying: ticker, Date: session,
				Expiry: expiry, Kind: kind, Strike: float64(strike), Close: model.Price(0.3), Trades: 10, Spot: 40,
				Valuation: &market.Valuation{Volatility: 0.3, Greeks: model.Greeks(0.3)}})
		}
	}
	return out, nil
}

func TestLiveIdeasAreBuiltAtTheSpotAndBookOfProfitAndStoreNothing(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	at := liveNow().Add(-time.Minute)
	// Profit sends the share and every option, each with a book around its price at 30%.
	live := &liveQuotes{quotes: []realtime.Quote{{Ticker: "ABCD4", Last: new(40.0), QuotedAt: at}}}
	chain, _ := (&fullChain{}).OptionsOn(t.Context(), "ABCD4", session)
	for _, o := range chain {
		live.quotes = append(live.quotes, realtime.Quote{Ticker: o.Ticker, Bid: new(o.Close * 0.95), Ask: new(o.Close * 1.05), QuotedAt: at})
	}
	data := &fullChain{}
	uc := appstrategy.NewSuggestLive(&transactor{}, fullAnalyser{}, data, readOnly{},
		appstrategy.RuleSource{Settings: settingsStub{}}, clock{}, nil, live, nil)
	got, err := uc.Execute(t.Context(), user, "ABCD4")
	if err != nil {
		t.Fatal(err)
	}
	if live.asked != user || got.Spot != 40 || !got.QuotedAt.Equal(at) || len(data.asked) != 1 {
		t.Errorf("Execute() = %+v, asked %v", got, data.asked)
	}
	books := map[string][2]float64{}
	for _, q := range live.quotes {
		if q.Bid != nil {
			books[q.Ticker] = [2]float64{*q.Bid, *q.Ask}
		}
	}
	if len(got.Items) == 0 {
		t.Fatal("no ideas to check")
	}
	for _, idea := range got.Items {
		for i, l := range idea.Legs {
			if p := idea.Priced[i]; p.Ticker != l.Ticker || !p.Live {
				t.Errorf("%s: leg %s priced %+v", idea.Key.Structure, l.Ticker, p)
			}
			book := books[l.Ticker]
			if want := map[strategy.Side]float64{strategy.Buy: book[1], strategy.Sell: book[0]}[l.Side]; l.Instrument != strategy.Stock && l.Price != want {
				t.Errorf("%s: %s %s at %v, want %v", idea.Key.Structure, l.Side, l.Ticker, l.Price, want)
			}
		}
	}
}

func TestLiveIdeasNeedAFreshQuoteOfTheShare(t *testing.T) {
	volatility := 0.3
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	stale := &liveQuotes{quotes: []realtime.Quote{{Ticker: "ABCD4", Last: new(41.0), QuotedAt: liveNow().Add(-time.Hour)}}}
	uc := appstrategy.NewSuggestLive(&transactor{}, analyser{volatility: &volatility, chart: &chart.Analysis{}}, &marketData{}, readOnly{},
		appstrategy.RuleSource{Settings: settingsStub{}}, clock{}, nil, stale, nil)
	if _, err := uc.Execute(t.Context(), user, "ABCD4"); !errors.Is(err, realtime.ErrNoLiveQuote) {
		t.Errorf("stale: %v", err)
	}
}

// freshnessAnalyser applies the rule of the analysis of an asset to its last
// bar, then stops: the prices are outdated when that bar is older than the
// session before the day asked.
type freshnessAnalyser struct{ last time.Time }

var errAnalysed = errors.New("analysed")

func (a freshnessAnalyser) Execute(_ context.Context, _ string, day time.Time) (appmarket.Analysis, error) {
	if market.Outdated(a.last, day) {
		return appmarket.Analysis{}, market.ErrOutdatedPrices
	}
	return appmarket.Analysis{}, errAnalysed
}

type clockAt time.Time

func (c clockAt) Now() time.Time { return time.Time(c) }

// During the session, the last bar is the session before until the close is
// imported: the live ideas read the day of now, not its hour.
func TestTheLiveIdeasReadTheBarsOfTheDayOfNow(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	for name, tc := range map[string]struct {
		now, last time.Time
		want      error
	}{
		"after a holiday":    {time.Date(2026, 12, 28, 18, 47, 0, 0, time.UTC), calendar.Date(2026, 12, 23), errAnalysed},
		"an ordinary day":    {time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC), calendar.Date(2026, 12, 21), errAnalysed},
		"a bar truly behind": {time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC), calendar.Date(2026, 12, 18), market.ErrOutdatedPrices},
	} {
		live := &liveQuotes{quotes: []realtime.Quote{{Ticker: "ABCD4", Last: new(40.0), QuotedAt: tc.now.Add(-time.Minute)}}}
		uc := appstrategy.NewSuggestLive(&transactor{}, freshnessAnalyser{last: tc.last}, &fullChain{}, readOnly{},
			appstrategy.RuleSource{Settings: settingsStub{}}, clockAt(tc.now), nil, live, nil)
		if _, err := uc.Execute(t.Context(), user, "ABCD4"); !errors.Is(err, tc.want) {
			t.Errorf("%s: Execute() = %v, want %v", name, err, tc.want)
		}
	}
}

// keeper keeps the ideas in memory, as the API does.
type keeper map[string]struct {
	ideas appstrategy.LiveIdeas
	at    time.Time
}

func (k keeper) Keep(user uuid.UUID, ticker string, ideas appstrategy.LiveIdeas, at time.Time) {
	k[user.String()+ticker] = struct {
		ideas appstrategy.LiveIdeas
		at    time.Time
	}{ideas, at}
}

func (k keeper) Kept(user uuid.UUID, ticker string) (appstrategy.LiveIdeas, time.Time, bool) {
	got, ok := k[user.String()+ticker]
	return got.ideas, got.at, ok
}

type movingClock struct{ at time.Time }

func (c *movingClock) Now() time.Time { return c.at }

func TestLiveIdeasAreKeptAndPricedAgainAtTheBookOfNow(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	clock := &movingClock{at: liveNow()}
	live := &liveQuotes{}
	chain, _ := (&fullChain{}).OptionsOn(t.Context(), "ABCD4", session)
	quote := func(spot, book float64) {
		live.quotes = []realtime.Quote{{Ticker: "ABCD4", Last: new(spot), QuotedAt: clock.at}}
		for _, o := range chain {
			live.quotes = append(live.quotes, realtime.Quote{Ticker: o.Ticker, Bid: new(o.Close * book), Ask: new(o.Close*book + 0.1), QuotedAt: clock.at})
		}
	}
	quote(40, 1)
	data := &fullChain{}
	uc := appstrategy.NewSuggestLive(&transactor{}, fullAnalyser{}, data, readOnly{},
		appstrategy.RuleSource{Settings: settingsStub{}}, clock, nil, live, keeper{})
	if _, err := uc.Priced(t.Context(), user, "ABCD4"); !errors.Is(err, realtime.ErrNoLiveIdeas) {
		t.Errorf("before any: %v", err)
	}
	first, err := uc.Execute(t.Context(), user, "ABCD4")
	if err != nil || len(first.Items) == 0 {
		t.Fatalf("Execute() = %d ideas, %v", len(first.Items), err)
	}
	// Twenty seconds later the book moved: the ideas kept are priced again.
	clock.at = clock.at.Add(20 * time.Second)
	quote(40.5, 1.2)
	got, err := uc.Priced(t.Context(), user, "ABCD4")
	if err != nil {
		t.Fatal(err)
	}
	if got.Spot != 40.5 || !got.QuotedAt.Equal(clock.at) || len(got.Items) != len(first.Items) {
		t.Errorf("Priced() spot %v at %v, %d ideas", got.Spot, got.QuotedAt, len(got.Items))
	}
	books := map[string][2]float64{}
	for _, q := range live.quotes {
		if q.Bid != nil {
			books[q.Ticker] = [2]float64{*q.Bid, *q.Ask}
		}
	}
	for _, idea := range got.Items {
		for _, l := range idea.Legs {
			book := books[l.Ticker]
			want := map[strategy.Side]float64{strategy.Buy: book[1], strategy.Sell: book[0]}[l.Side]
			if l.Instrument == strategy.Stock {
				want = 40.5
			}
			if l.Price != want {
				t.Errorf("%s: %s %s at %v, want %v", idea.Key.Structure, l.Side, l.Ticker, l.Price, want)
			}
		}
	}
	// Within thirty seconds a new call answers the ideas kept; past it, the
	// engine runs again.
	if _, err := uc.Execute(t.Context(), user, "ABCD4"); err != nil || len(data.asked) != 1 {
		t.Errorf("within 30s: ran %d times, %v", len(data.asked), err)
	}
	clock.at = clock.at.Add(11 * time.Second)
	quote(40.5, 1.2)
	if _, err := uc.Execute(t.Context(), user, "ABCD4"); err != nil || len(data.asked) != 2 {
		t.Errorf("past 30s: ran %d times, %v", len(data.asked), err)
	}
	clock.at = clock.at.Add(appstrategy.KeepLiveIdeas + time.Second)
	quote(40.5, 1.2)
	if _, err := uc.Priced(t.Context(), user, "ABCD4"); !errors.Is(err, realtime.ErrNoLiveIdeas) {
		t.Errorf("kept too long: %v", err)
	}
	if _, err := uc.Priced(t.Context(), identity.Identity{TenantID: user.TenantID, UserID: uuid.New()}, "ABCD4"); !errors.Is(err, realtime.ErrNoLiveIdeas) {
		t.Errorf("another user: %v", err)
	}
}

// enteringAnalyser reads an uptrend that the chart enters, above its average.
type enteringAnalyser struct{}

func (enteringAnalyser) Execute(ctx context.Context, ticker string, day time.Time) (appmarket.Analysis, error) {
	analysis, err := fullAnalyser{}.Execute(ctx, ticker, day)
	a := analysis.Chart
	a.Thresholds = chart.DefaultThresholds
	a.Indicators = chart.Indicators{ATR: new(0.8), SMA20: new(39.5), RSI: new(58.0)}
	a.Decision = chart.Decide(*a, analysis.Close, a.Thresholds)
	analysis.Watch = &chart.Watch{Confirm: 40.6, Target: 43, Stop: new(39.0)}
	return analysis, err
}

func TestALiveIdeaStopsEnteringWhenThePriceOfTheDayLosesTheAverage(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	clock := &movingClock{at: liveNow()}
	live := &liveQuotes{quotes: []realtime.Quote{{Ticker: "ABCD4", Last: new(40.1), QuotedAt: clock.at}}}
	uc := appstrategy.NewSuggestLive(&transactor{}, enteringAnalyser{}, &fullChain{}, readOnly{},
		appstrategy.RuleSource{Settings: settingsStub{}}, clock, nil, live, keeper{})
	first, err := uc.Execute(t.Context(), user, "ABCD4")
	if err != nil {
		t.Fatal(err)
	}
	entering := map[strategy.Structure]bool{}
	for _, idea := range first.Items {
		o := idea.Outlook
		if o == nil || o.Evidence == nil || o.Evidence.Price != 40.1 || o.Evidence.Close != 40 {
			t.Fatalf("%s: outlook %+v", idea.Key.Structure, o)
		}
		if o.Now && o.Fit == strategy.FitFor {
			entering[idea.Key.Structure] = true
		}
	}
	if len(entering) == 0 {
		t.Fatal("no idea to enter")
	}
	// Seconds later the share trades below its average of 39.50.
	clock.at = clock.at.Add(5 * time.Second)
	live.quotes = []realtime.Quote{{Ticker: "ABCD4", Last: new(39.2), QuotedAt: clock.at}}
	again, err := uc.Priced(t.Context(), user, "ABCD4")
	if err != nil {
		t.Fatal(err)
	}
	for _, idea := range again.Items {
		if o := idea.Outlook; entering[idea.Key.Structure] && (o.Now || o.Trigger == nil || o.Trigger.Price != 39.5 || o.Evidence.Price != 39.2) {
			t.Errorf("%s still enters: %+v", idea.Key.Structure, o)
		}
	}
	for _, idea := range first.Items {
		if entering[idea.Key.Structure] && !idea.Outlook.Now {
			t.Errorf("%s: the ideas kept changed", idea.Key.Structure)
		}
	}
}
