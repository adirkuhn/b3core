package strategy

import (
	"context"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/application"
	appmarket "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// EvaluateInput is a strategy built by hand on an asset.
type EvaluateInput struct {
	User   identity.Identity
	Ticker string
	Orders []strategy.Order
}

// Evaluation is a strategy priced at the last session of its asset.
type Evaluation struct {
	Ticker   string
	Date     time.Time
	Spot     float64
	Expiry   time.Time
	Sessions int
	Legs     strategy.Position
	strategy.Evaluation
	// Returns is nil without a rate or when the profit has no limit.
	Returns *strategy.Returns
}

// Evaluate measures a strategy built by hand. It saves nothing.
type Evaluate struct {
	transactor application.Transactor
	analyser   Analyser
	market     MarketData
	settings   settings.Repository
	clock      application.Clock
}

// NewEvaluate wires the use case.
func NewEvaluate(transactor application.Transactor, analyser Analyser, market MarketData, settings settings.Repository,
	clock application.Clock) *Evaluate {
	return &Evaluate{transactor, analyser, market, settings, clock}
}

// Execute prices the legs at the last session and measures the position.
func (uc *Evaluate) Execute(ctx context.Context, input EvaluateInput) (Evaluation, error) {
	// The analysis reads the market in a transaction of its own.
	analysis, err := uc.analyser.Execute(ctx, input.Ticker, calendar.Today(uc.clock.Now()))
	if err != nil {
		return Evaluation{}, err
	}
	if analysis.Outdated {
		return Evaluation{}, market.ErrOutdatedPrices
	}
	rules, err := rulesOf(ctx, uc.transactor, uc.settings)
	if err != nil {
		return Evaluation{}, fmt.Errorf("price strategy: settings: %w", err)
	}
	var e Evaluation
	err = uc.transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) (err error) {
		e, err = price(ctx, uc.market, analysis, input.Orders, rules.Fees)
		return err
	})
	return e, err
}

// price composes and measures orders at the session of an analysis. It
// reads the market in the transaction of the context.
func price(ctx context.Context, data MarketData, analysis appmarket.Analysis, orders []strategy.Order,
	fees strategy.Fees) (Evaluation, error) {
	options, err := data.OptionsOn(ctx, analysis.Ticker, analysis.Date)
	if err != nil {
		return Evaluation{}, fmt.Errorf("price strategy: options: %w", err)
	}
	legs, expiry, err := strategy.Compose(analysis.Ticker, analysis.Close, options, orders)
	if err != nil {
		return Evaluation{}, err
	}
	sessions := calendar.SessionsBetween(analysis.Date, expiry)
	var prices *pricing.Distribution
	var returns *strategy.Returns
	if analysis.Volatility != nil {
		rate, err := data.RateOn(ctx, analysis.Date)
		if err != nil {
			return Evaluation{}, fmt.Errorf("price strategy: rate: %w", err)
		}
		prices = &pricing.Distribution{Spot: analysis.Close, Volatility: *analysis.Volatility,
			Years: float64(sessions) / pricing.SessionsPerYear, Rate: pricing.ContinuousRate(rate.Selic)}
		if r, ok := strategy.ReturnsOf(legs, sessions, rate.Selic, fees.For(strategy.Custom)); ok {
			returns = &r
		}
	}
	return Evaluation{Ticker: analysis.Ticker, Date: analysis.Date, Spot: analysis.Close, Expiry: expiry, Sessions: sessions,
		Legs: legs, Evaluation: strategy.Evaluate(legs, options, prices), Returns: returns}, nil
}
