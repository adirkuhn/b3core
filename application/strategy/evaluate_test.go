package strategy_test

import (
	"context"
	"errors"
	"math"
	"sync"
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
	"github.com/adirkuhn/b3core/domain/strategy"
)

var session = calendar.Date(2026, 12, 18)

type analyser struct {
	volatility *float64
	chart      *chart.Analysis
	outdated   bool
	err        error
}

func (a analyser) Execute(ctx context.Context, ticker string, _ time.Time) (appmarket.Analysis, error) {
	if ctx.Value(inTenant{}) != nil {
		return appmarket.Analysis{}, errors.New("the analysis opens a transaction of its own")
	}
	return appmarket.Analysis{Ticker: ticker, Date: session, Close: 40, Volatility: a.volatility, Chart: a.chart, Outdated: a.outdated}, a.err
}

type inTenant struct{}

type transactor struct {
	mu      sync.Mutex
	tenants []uuid.UUID
}

func (t *transactor) WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(ctx context.Context) error) error {
	t.mu.Lock()
	t.tenants = append(t.tenants, tenantID)
	t.mu.Unlock()
	return fn(context.WithValue(ctx, inTenant{}, true))
}

type marketData struct {
	mu    sync.Mutex
	asked []string
}

func (m *marketData) OptionsOn(ctx context.Context, ticker string, date time.Time) ([]market.OptionQuote, error) {
	if ctx.Value(inTenant{}) == nil {
		return nil, errors.New("options are read in a tenant transaction")
	}
	m.mu.Lock()
	m.asked = append(m.asked, ticker+" "+date.Format(time.DateOnly))
	m.mu.Unlock()
	expiry := calendar.Date(2027, 1, 15)
	return []market.OptionQuote{
		{Ticker: "ABCDA40", Underlying: ticker, Expiry: expiry, Kind: pricing.Call, Strike: 40, Close: 2},
		{Ticker: "ABCDA44", Underlying: ticker, Expiry: expiry, Kind: pricing.Call, Strike: 44, Close: 0.5},
	}, nil
}

// MovesOnResults knows no results.
func (m *marketData) MovesOnResults(context.Context, string, time.Time, int) ([]float64, error) {
	return nil, nil
}

func (m *marketData) RateOn(ctx context.Context, _ time.Time) (market.Rate, error) {
	if ctx.Value(inTenant{}) == nil {
		return market.Rate{}, errors.New("rates are read in a tenant transaction")
	}
	return market.Rate{Selic: 0.15}, nil
}

type clock struct{}

func (clock) Now() time.Time { return session.Add(20 * time.Hour) }

func TestEvaluate(t *testing.T) {
	volatility := 0.3
	data := &marketData{}
	tx := &transactor{}
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	uc := appstrategy.NewEvaluate(tx, analyser{volatility: &volatility}, data, appstrategy.RuleSource{Settings: settingsStub{}}, clock{})
	orders := []strategy.Order{{Side: strategy.Buy, Ticker: "ABCDA40", Quantity: 100}, {Side: strategy.Sell, Ticker: "ABCDA44", Quantity: 100}}

	got, err := uc.Execute(context.Background(), appstrategy.EvaluateInput{User: user, Ticker: "ABCD4", Orders: orders})
	if err != nil {
		t.Fatal(err)
	}
	if len(data.asked) != 1 || data.asked[0] != "ABCD4 2026-12-18" || tx.tenants[len(tx.tenants)-1] != user.TenantID {
		t.Errorf("asked for options of %v", data.asked)
	}
	sessions := calendar.SessionsBetween(session, calendar.Date(2027, 1, 15))
	prices := pricing.Distribution{Spot: 40, Volatility: 0.3, Years: float64(sessions) / pricing.SessionsPerYear, Rate: pricing.ContinuousRate(0.15)}
	if got.Sessions != sessions || got.Spot != 40 || !got.Date.Equal(session) || len(got.Legs) != 2 || got.Cost != 150 ||
		got.Probability == nil || math.Abs(*got.Probability-prices.ProbabilityAbove(41.5)) > 1e-9 {
		t.Errorf("evaluation = %+v", got)
	}

	// Without a volatility the probability stays unknown, and the rest is still measured.
	got, err = appstrategy.NewEvaluate(tx, analyser{}, &marketData{}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{}).Execute(context.Background(), appstrategy.EvaluateInput{User: user, Ticker: "ABCD4", Orders: orders})
	if err != nil || got.Probability != nil || got.MaxLoss == nil {
		t.Errorf("without volatility: %+v, %v", got, err)
	}

	_, err = uc.Execute(context.Background(), appstrategy.EvaluateInput{User: user, Ticker: "ABCD4", Orders: orders[:0]})
	if !errors.Is(err, strategy.ErrInvalidLegs) {
		t.Errorf("no legs: %v", err)
	}
	_, err = appstrategy.NewEvaluate(tx, analyser{err: market.ErrAssetNotFound}, data, appstrategy.RuleSource{Settings: settingsStub{}}, clock{}).Execute(context.Background(), appstrategy.EvaluateInput{User: user, Ticker: "ZZZZ4", Orders: orders})
	if !errors.Is(err, market.ErrAssetNotFound) {
		t.Errorf("unknown asset: %v", err)
	}
}

// Positions are not built on the prices of a session long gone.
func TestOutdatedPricesBuildNothing(t *testing.T) {
	volatility := 0.3
	old := analyser{volatility: &volatility, chart: &chart.Analysis{Regime: chart.Uptrend}, outdated: true}
	user := identity.Identity{UserID: uuid.New(), TenantID: uuid.New()}
	orders := []strategy.Order{{Side: strategy.Buy, Ticker: "ABCDA40", Quantity: 100}}
	_, evaluated := appstrategy.NewEvaluate(&transactor{}, old, &marketData{}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{}).
		Execute(t.Context(), appstrategy.EvaluateInput{User: user, Ticker: "ABCD4", Orders: orders})
	_, saved := appstrategy.NewSave(&transactor{}, old, &marketData{}, nil, appstrategy.RuleSource{Settings: settingsStub{}}, nil, clock{}).
		Execute(t.Context(), appstrategy.SaveInput{User: user, Ticker: "ABCD4", Orders: orders})
	_, suggested := appstrategy.NewSuggest(&transactor{}, old, &marketData{}, nil, appstrategy.RuleSource{}, nil, clock{}, nil).
		Execute(t.Context(), appstrategy.SuggestInput{User: user, Ticker: "ABCD4"})
	for name, err := range map[string]error{"evaluate": evaluated, "save": saved, "suggest": suggested} {
		if !errors.Is(err, market.ErrOutdatedPrices) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
