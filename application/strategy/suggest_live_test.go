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
		appstrategy.RuleSource{Settings: settingsStub{}}, clock{}, nil, live)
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
		appstrategy.RuleSource{Settings: settingsStub{}}, clock{}, nil, stale)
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
			appstrategy.RuleSource{Settings: settingsStub{}}, clockAt(tc.now), nil, live)
		if _, err := uc.Execute(t.Context(), user, "ABCD4"); !errors.Is(err, tc.want) {
			t.Errorf("%s: Execute() = %v, want %v", name, err, tc.want)
		}
	}
}
