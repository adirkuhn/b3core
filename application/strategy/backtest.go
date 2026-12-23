package strategy

import (
	"context"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/application"
	appmarket "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// backtestSessions is more than any suggested position lives.
const backtestSessions = 300

// BacktestData reads what the engine needs on a past session, and the
// prices that followed it.
type BacktestData interface {
	MarketData
	Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error)
	OptionCloses(ctx context.Context, expiry time.Time, tickers []string, from time.Time) ([]strategy.LegClose, error)
}

// BacktestInput names the asset and the past session.
type BacktestInput struct {
	User   identity.Identity
	Ticker string
	Date   time.Time
}

// Tested is an idea of the engine and what its plan would have made.
type Tested struct {
	Idea strategy.Idea
	Run  strategy.Run
}

// Backtested is what the engine would have suggested after a session, with
// today's rules, and how each idea would have ended.
type Backtested struct {
	Ticker string
	// Date is the session analysed: the last one up to the date asked for.
	Date time.Time
	Spot float64
	// Until is the day of a split or similar event that ends the prices
	// that can be compared, and nil without one.
	Until *time.Time
	Ideas []Tested
}

// Backtest reruns the engine on a past session and follows its ideas on the
// stored closes. It saves nothing.
type Backtest struct {
	transactor application.Transactor
	analyser   Analyser
	market     BacktestData
	settings   settings.Repository
	clock      application.Clock
	ratings    Ratings
}

// NewBacktest wires the use case. Ratings may be nil.
func NewBacktest(transactor application.Transactor, analyser Analyser, market BacktestData, settings settings.Repository,
	clock application.Clock, ratings Ratings) *Backtest {
	return &Backtest{transactor, analyser, market, settings, clock, ratings}
}

// Execute returns strategy.ErrNoLaterSessions for a date without sessions after it.
func (uc *Backtest) Execute(ctx context.Context, input BacktestInput) (Backtested, error) {
	today := calendar.Today(uc.clock.Now())
	if !input.Date.Before(today) {
		return Backtested{}, strategy.ErrNoLaterSessions
	}
	// The analysis reads the market in a transaction of its own.
	analysis, err := uc.analyser.Execute(ctx, input.Ticker, input.Date)
	if err != nil {
		return Backtested{}, err
	}
	rules, err := rulesOf(ctx, uc.transactor, uc.settings)
	if err != nil {
		return Backtested{}, err
	}
	quality, err := qualityOf(ctx, uc.ratings, input.User, analysis.Ticker)
	if err != nil {
		return Backtested{}, err
	}
	return uc.testOn(ctx, input.User, analysis, rules, quality, func(strategy.Structure) bool { return true })
}

// testOn follows the ideas of an analysis whose structure is kept.
func (uc *Backtest) testOn(ctx context.Context, user identity.Identity, analysis appmarket.Analysis, rules strategy.Rules,
	quality *strategy.Quality, keep func(strategy.Structure) bool) (Backtested, error) {
	result := Backtested{Ticker: analysis.Ticker, Date: analysis.Date, Spot: analysis.Close}
	err := uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		bars, err := uc.market.Bars(ctx, analysis.Ticker, calendar.SessionsAfter(analysis.Date, backtestSessions), backtestSessions+1)
		if err != nil {
			return fmt.Errorf("backtest: bars: %w", err)
		}
		spots, until := spotsAfter(bars, analysis.Date)
		if len(spots) < 2 {
			return strategy.ErrNoLaterSessions
		}
		result.Until = until
		ideas, err := ideasFor(ctx, uc.market, analysis, rules, quality)
		if err != nil {
			return err
		}
		for _, idea := range ideas {
			if !keep(idea.Structure) {
				continue
			}
			closes, err := uc.closesOf(ctx, idea, analysis.Date)
			if err != nil {
				return err
			}
			series := strategy.SymbolOf(idea.Legs, closes, spots)
			result.Ideas = append(result.Ideas, Tested{Idea: idea, Run: strategy.Simulate(idea, analysis.Date, series)})
		}
		return nil
	})
	return result, err
}

// spotsAfter returns the closes from the date on, up to a split or similar
// event, whose day it returns.
func spotsAfter(bars []market.AssetBar, date time.Time) (map[time.Time]float64, *time.Time) {
	var after []chart.Bar
	for _, b := range bars {
		if !b.Date.Before(date) {
			after = append(after, b.Bar)
		}
	}
	var until *time.Time
	if i, found := chart.FirstCorporateAction(after); found {
		until = &after[i].Date
		after = after[:i]
	}
	spots := make(map[time.Time]float64, len(after))
	for _, b := range after {
		spots[b.Date] = b.Close
	}
	return spots, until
}

// closesOf reads the closes of the option legs, by expiry.
func (uc *Backtest) closesOf(ctx context.Context, idea strategy.Idea, from time.Time) ([]strategy.LegClose, error) {
	byExpiry := map[time.Time][]string{}
	for _, l := range idea.Legs {
		if l.Instrument == strategy.Stock {
			continue
		}
		expiry := idea.Expiry
		if l.Later != nil {
			expiry = l.Later.Expiry
		}
		byExpiry[expiry] = append(byExpiry[expiry], l.Ticker)
	}
	var closes []strategy.LegClose
	for expiry, tickers := range byExpiry {
		found, err := uc.market.OptionCloses(ctx, expiry, tickers, from)
		if err != nil {
			return nil, fmt.Errorf("backtest: option closes: %w", err)
		}
		closes = append(closes, found...)
	}
	return closes, nil
}
