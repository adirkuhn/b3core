package strategy

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// SaveInput is a strategy built by hand that its author wants to keep.
type SaveInput struct {
	User   identity.Identity
	Ticker string
	Orders []strategy.Order
	Origin events.Origin
}

// Saved is the strategy recorded as a suggestion with legs per unit, and the
// number of units that was asked for.
type Saved struct {
	Suggestion strategy.Suggestion
	Units      int
}

// Save records a strategy built by hand as an open suggestion of its author,
// so that it can be executed into the journal like any suggestion.
type Save struct {
	transactor  application.Transactor
	analyser    Analyser
	market      MarketData
	suggestions strategy.Suggestions
	settings    settings.Repository
	recorder    events.Recorder
	clock       application.Clock
}

// NewSave wires the use case.
func NewSave(transactor application.Transactor, analyser Analyser, market MarketData, suggestions strategy.Suggestions,
	settings settings.Repository, recorder events.Recorder, clock application.Clock) *Save {
	return &Save{transactor, analyser, market, suggestions, settings, recorder, clock}
}

// Execute prices the legs at the last session and records them.
func (uc *Save) Execute(ctx context.Context, input SaveInput) (Saved, error) {
	now := uc.clock.Now()
	// The analysis reads the market in a transaction of its own.
	analysis, err := uc.analyser.Execute(ctx, input.Ticker, calendar.Today(now))
	if err != nil {
		return Saved{}, err
	}
	if analysis.Outdated {
		return Saved{}, market.ErrOutdatedPrices
	}
	if analysis.Chart == nil {
		return Saved{}, strategy.ErrNoChart
	}
	rules, err := rulesOf(ctx, uc.transactor, uc.settings)
	if err != nil {
		return Saved{}, fmt.Errorf("save strategy: settings: %w", err)
	}
	var saved Saved
	err = uc.transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) error {
		e, err := price(ctx, uc.market, analysis, input.Orders, rules.Fees)
		if err != nil {
			return err
		}
		count, err := uc.suggestions.CountCustom(ctx, input.User.UserID, analysis.Ticker, analysis.Date)
		if err != nil {
			return err
		}
		if count >= strategy.MaxCustomPerDay {
			return strategy.ErrTooManyStrategies
		}
		legs, units := strategy.PerUnit(e.Legs)
		var probability float64
		if e.Probability != nil {
			probability = *e.Probability
		}
		s := strategy.Suggestion{ID: uuid.Must(uuid.NewV7()), UserID: input.User.UserID, Key: keyOf(analysis, strategy.Custom),
			Date: analysis.Date, Status: strategy.Open, CreatedAt: now,
			Idea: strategy.Idea{Structure: strategy.Custom, Expiry: e.Expiry, Legs: legs, Levels: strategy.Levels{Entry: analysis.Close},
				ProbChart: analysis.Chart.Score, ProbTheoretical: probability, Returns: e.Returns}}
		if _, err := uc.suggestions.Add(ctx, input.User.TenantID, s); err != nil {
			return err
		}
		event, err := events.NewSuggestionCreated(input.User.TenantID, payloadOf(s), input.Origin, now)
		if err != nil {
			return err
		}
		saved = Saved{Suggestion: s, Units: units}
		return uc.recorder.Record(ctx, event)
	})
	return saved, err
}
