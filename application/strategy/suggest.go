// Package strategy contains the use cases around suggestions and scenarios.
package strategy

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	appmarket "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// Analyser runs the quantitative engine.
type Analyser interface {
	Execute(ctx context.Context, ticker string, date time.Time) (appmarket.Analysis, error)
}

// MarketData provides the prices that suggestions are made of.
type MarketData interface {
	OptionsOn(ctx context.Context, ticker string, date time.Time) ([]market.OptionQuote, error)
	RateOn(ctx context.Context, date time.Time) (market.Rate, error)
	// MovesOnResults is how much the share moved on each of the last results
	// of its company before a day, newest first.
	MovesOnResults(ctx context.Context, ticker string, before time.Time, limit int) ([]float64, error)
}

// SuggestInput names the asset and the logged in user.
type SuggestInput struct {
	User   identity.Identity
	Ticker string
	Origin events.Origin
}

// Suggest creates suggestions from the last session of an asset.
type Suggest struct {
	transactor  application.Transactor
	analyser    Analyser
	market      MarketData
	suggestions strategy.Suggestions
	settings    RuleSource
	recorder    events.Recorder
	clock       application.Clock
	ratings     Ratings
}

// NewSuggest wires the use case. Ratings may be nil: then no structure needs
// the quality of the company.
func NewSuggest(transactor application.Transactor, analyser Analyser, market MarketData, suggestions strategy.Suggestions,
	settings RuleSource, recorder events.Recorder, clock application.Clock, ratings Ratings) *Suggest {
	return &Suggest{transactor, analyser, market, suggestions, settings, recorder, clock, ratings}
}

// Execute returns the suggestions of the last session, and creates them the
// first time. The result is empty when nothing fits.
func (uc *Suggest) Execute(ctx context.Context, input SuggestInput) ([]strategy.Suggestion, error) {
	now := uc.clock.Now()
	analysis, err := uc.analyser.Execute(ctx, input.Ticker, calendar.Today(now))
	if err != nil {
		return nil, err
	}
	if analysis.Outdated {
		return nil, market.ErrOutdatedPrices
	}
	rules, err := uc.settings.Rules(ctx, uc.transactor)
	if err != nil {
		return nil, err
	}
	quality, err := qualityOf(ctx, uc.ratings, input.User, analysis.Ticker)
	if err != nil {
		return nil, err
	}
	var found []strategy.Suggestion
	err = uc.transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) (err error) {
		found, err = uc.suggestions.OfDay(ctx, input.User.UserID, analysis.Ticker, analysis.Date)
		if err != nil || len(found) > 0 {
			return err
		}
		ideas, err := ideasFor(ctx, uc.market, analysis, rules, quality)
		if err != nil {
			return err
		}
		for _, idea := range ideas {
			if err := uc.add(ctx, input, analysis, idea, now); err != nil {
				return err
			}
		}
		// Reading again also returns what a parallel request has added.
		found, err = uc.suggestions.OfDay(ctx, input.User.UserID, analysis.Ticker, analysis.Date)
		return err
	})
	return strategy.SortByOdds(found, strategy.ByTheoretical), err
}

func (uc *Suggest) add(ctx context.Context, input SuggestInput, analysis appmarket.Analysis, idea strategy.Idea, now time.Time) error {
	key := keyOf(analysis, idea.Structure)
	histories, err := uc.suggestions.Histories(ctx, input.User.UserID, key)
	if err != nil {
		return err
	}
	s := strategy.Suggestion{ID: uuid.Must(uuid.NewV7()), UserID: input.User.UserID, Key: key, Date: analysis.Date, Idea: idea,
		History: strategy.ChooseHistory(histories), Outlook: outlookOf(analysis, idea, analysis.Close), Status: strategy.Open, CreatedAt: now}
	added, err := uc.suggestions.Add(ctx, input.User.TenantID, s)
	if err != nil || !added {
		return err
	}
	event, err := events.NewSuggestionCreated(input.User.TenantID, payloadOf(s), input.Origin, now)
	if err != nil {
		return err
	}
	return uc.recorder.Record(ctx, event)
}

func payloadOf(s strategy.Suggestion) events.SuggestionPayload {
	return events.SuggestionPayload{SuggestionID: s.ID, Underlying: s.Underlying, Structure: string(s.Key.Structure)}
}

// ideasFor returns nothing when the history or the options do not suffice.
func ideasFor(ctx context.Context, data MarketData, analysis appmarket.Analysis, rules strategy.Rules, quality company) ([]strategy.Idea, error) {
	ideas, _, err := consider(ctx, data, analysis, rules, quality)
	return ideas, err
}

// consider also tells the structures left out, and why.
func consider(ctx context.Context, data MarketData, analysis appmarket.Analysis, rules strategy.Rules,
	quality company) ([]strategy.Idea, []strategy.Rejection, error) {
	return considerOn(ctx, data, analysis, rules, quality, nil)
}

// considerOn lets a caller change the options of the session before the
// engine reads them, at the Selic of the session.
func considerOn(ctx context.Context, data MarketData, analysis appmarket.Analysis, rules strategy.Rules, quality company,
	adjust func(options []market.OptionQuote, selic float64) []market.OptionQuote) ([]strategy.Idea, []strategy.Rejection, error) {
	if analysis.Chart == nil || analysis.Volatility == nil {
		return nil, nil, nil
	}
	options, err := data.OptionsOn(ctx, analysis.Ticker, analysis.Date)
	if err != nil {
		return nil, nil, err
	}
	rate, err := data.RateOn(ctx, analysis.Date)
	if err != nil {
		return nil, nil, err
	}
	moves, err := data.MovesOnResults(ctx, analysis.Ticker, analysis.Date, strategy.LastResults)
	if err != nil {
		return nil, nil, err
	}
	if adjust != nil {
		options = adjust(options, rate.Selic)
	}
	var typical *float64
	if move, ok := strategy.TypicalMove(moves); ok {
		typical = &move
	}
	ideas, rejected := strategy.Consider(strategy.Situation{Date: analysis.Date, Rules: rules, Spot: analysis.Close, Chart: *analysis.Chart,
		Rank: analysis.VolatilityRank, Volatility: *analysis.Volatility, Calendar: analysis.Calendar, Selic: rate.Selic, Options: options,
		Quality: quality.quality, Release: quality.releaseAfter(analysis.Date), ResultsMove: typical})
	return ideas, rejected, nil
}

func keyOf(analysis appmarket.Analysis, structure strategy.Structure) strategy.Key {
	return strategy.Key{Underlying: analysis.Ticker, Structure: structure, Regime: analysis.Chart.Regime,
		Bracket: analysis.Bracket, Season: strategy.SeasonOf(analysis.Calendar)}
}

// outlookOf joins the idea to the reading of the chart, nil without one. The
// move is what the price usually travels until the expiry: by the implied
// volatility when known, by a usual day (ATR) otherwise. The price is the
// close of the session, or that of the day after it.
func outlookOf(analysis appmarket.Analysis, idea strategy.Idea, price float64) *strategy.Outlook {
	if analysis.Chart == nil {
		return nil
	}
	sessions := float64(max(1, calendar.SessionsBetween(analysis.Date, idea.Expiry)))
	var move float64
	switch {
	case analysis.Volatility != nil && *analysis.Volatility > 0:
		move = price * *analysis.Volatility * math.Sqrt(sessions/252)
	case analysis.Chart.Indicators.ATR != nil:
		move = *analysis.Chart.Indicators.ATR * math.Sqrt(sessions)
	default:
		return nil
	}
	o := strategy.OutlookAt(idea.Legs, *analysis.Chart, analysis.Watch, analysis.Close, price, move)
	return &o
}
