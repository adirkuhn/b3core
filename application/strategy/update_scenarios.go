package strategy

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/application"
	appmarket "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

const (
	// earlierSessions are needed before the chart can be analysed.
	earlierSessions = 59
	// sessionsPerRun keeps a run far below its time limit. The next run goes on.
	sessionsPerRun = 100
	settledPerStep = 1000
	// longestLife is more than the sessions from a scenario to its expiry.
	longestLife = 60
)

// PastMarket provides past market data.
type PastMarket interface {
	MarketData
	Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error)
}

// UpdateScenarios creates the scenarios that are missing and settles those
// that have expired.
type UpdateScenarios struct {
	transactor application.Transactor
	market     PastMarket
	scenarios  strategy.Scenarios
	settings   settings.Repository
	recorder   events.Recorder
	clock      application.Clock
	ratings    Ratings
}

// NewUpdateScenarios wires the use case. Ratings may be nil.
func NewUpdateScenarios(transactor application.Transactor, market PastMarket, scenarios strategy.Scenarios, settings settings.Repository,
	recorder events.Recorder, clock application.Clock, ratings Ratings) *UpdateScenarios {
	return &UpdateScenarios{transactor, market, scenarios, settings, recorder, clock, ratings}
}

// Execute returns the number of created and settled scenarios. It does not
// depend on the date of the input, because it looks for what is missing.
func (uc *UpdateScenarios) Execute(ctx context.Context, input appmarket.ImportInput) (int, error) {
	var sessions []time.Time
	var thresholds chart.Thresholds
	var rules strategy.Rules
	err := uc.inSystem(ctx, func(ctx context.Context) error {
		values, err := uc.settings.All(ctx)
		if err != nil {
			return err
		}
		thresholds, rules = settings.Values(values).Thresholds(), settings.Values(values).Rules()
		sessions, err = uc.scenarios.MissingSessions(ctx, earlierSessions, sessionsPerRun)
		return err
	})
	if err != nil {
		return 0, err
	}
	var rated map[string]*strategy.Quality
	if len(sessions) > 0 {
		if rated, err = qualities(ctx, uc.ratings); err != nil {
			return 0, err
		}
	}
	var total events.ScenariosPayload
	for _, session := range sessions {
		n, rejected, err := uc.create(ctx, session, thresholds, rules, rated)
		if err != nil {
			return 0, err
		}
		total.Created += n
		for k, v := range rejected {
			if total.Rejected == nil {
				total.Rejected = map[string]int{}
			}
			total.Rejected[k] += v
		}
	}
	for {
		n, err := uc.settle(ctx)
		if err != nil {
			return 0, err
		}
		total.Settled += n
		if n < settledPerStep {
			break
		}
	}
	if total.Created+total.Settled == 0 {
		return 0, nil
	}
	event, err := events.NewScenariosUpdated(settings.SystemTenant, input.Date, total, input.Origin, uc.clock.Now())
	if err != nil {
		return 0, err
	}
	return total.Created + total.Settled, uc.inSystem(ctx, func(ctx context.Context) error { return uc.recorder.Record(ctx, event) })
}

func (uc *UpdateScenarios) inSystem(ctx context.Context, fn func(context.Context) error) error {
	return uc.transactor.WithTenant(ctx, settings.SystemTenant, fn)
}

// create uses only data up to the session.
func (uc *UpdateScenarios) create(ctx context.Context, session time.Time, thresholds chart.Thresholds, rules strategy.Rules,
	rated map[string]*strategy.Quality) (int, map[string]int, error) {
	var found []strategy.Scenario
	var rejections map[string]int
	err := uc.inSystem(ctx, func(ctx context.Context) error {
		tickers, err := uc.scenarios.Optionable(ctx, session)
		if err != nil {
			return err
		}
		for _, ticker := range tickers {
			bars, err := uc.market.Bars(ctx, ticker, session, appmarket.AnalysedBars)
			if err != nil {
				return err
			}
			analysis := appmarket.Analyse(bars, thresholds)
			analysis.Bracket = strategy.BracketOf(analysis.VolatilityRank, rules)
			ideas, rejected, err := consider(ctx, uc.market, analysis, rules, rated[ticker])
			if err != nil {
				return err
			}
			for _, idea := range ideas {
				found = append(found, strategy.Scenario{Key: keyOf(analysis, idea.Structure), Date: session, Expiry: idea.Expiry,
					Legs: idea.Legs, Idea: &idea})
			}
			for _, r := range rejected {
				if rejections == nil {
					rejections = map[string]int{}
				}
				rejections[rejectionKey(r)]++
			}
		}
		return uc.scenarios.Save(ctx, found)
	})
	return len(found), rejections, err
}

// rejectionKey counts the structures left out by structure and reason, such
// as bull_put_spread:no_strikes.
func rejectionKey(r strategy.Rejection) string {
	if r.Structure == "" {
		return string(r.Reason)
	}
	return string(r.Structure) + ":" + string(r.Reason)
}

func (uc *UpdateScenarios) settle(ctx context.Context) (int, error) {
	var outcomes []strategy.Outcome
	err := uc.inSystem(ctx, func(ctx context.Context) error {
		expired, err := uc.scenarios.Expired(ctx, settledPerStep)
		if err != nil {
			return err
		}
		var bars []market.AssetBar
		for i, s := range expired {
			// They are ordered by asset and expiry, so most share their bars.
			if i == 0 || s.Underlying != expired[i-1].Underlying || !s.Expiry.Equal(expired[i-1].Expiry) {
				if bars, err = uc.market.Bars(ctx, s.Underlying, s.Expiry, longestLife); err != nil {
					return err
				}
			}
			outcomes = append(outcomes, strategy.Outcome{Scenario: s, Profit: profitOf(s, bars)})
		}
		return uc.scenarios.Settle(ctx, outcomes)
	})
	return len(outcomes), err
}

// profitOf returns nil when prices before and after are not comparable.
func profitOf(s strategy.Scenario, bars []market.AssetBar) *float64 {
	prices := make([]chart.Bar, len(bars))
	for i, b := range bars {
		prices[i] = b.Bar
	}
	prices = chart.SinceCorporateAction(prices)
	if len(prices) == 0 || prices[0].Date.After(s.Date) || !prices[len(prices)-1].Date.After(s.Date) {
		return nil
	}
	return new(s.Legs.ProfitAt(prices[len(prices)-1].Close))
}
