package market

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// AnalysedBars covers the longest average and the window of the IV Rank.
const AnalysedBars = 300

// HorizonBars covers the 104 weeks of the long horizon.
const HorizonBars = 520

// Analysis is everything the engine says about an asset after a session.
type Analysis struct {
	Ticker string
	Date   time.Time
	Close  float64
	// Sessions is how many unadjusted bars could be used.
	Sessions int
	// Chart is nil when the history is too short.
	Chart *chart.Analysis
	// Volatility is the implied volatility at the money, if known.
	Volatility     *float64
	VolatilityRank *pricing.VolatilityRank
	// Bracket tells whether options are cheap, fair or rich, by the rules of
	// the settings. AnalyseAsset sets it; who calls Analyse sets it with
	// strategy.BracketOf.
	Bracket  strategy.Bracket
	Calendar calendar.Context
	// Horizons and Agreement are filled by AnalyseAsset only. A horizon
	// without enough history is left out, and Agreement is nil without any.
	Horizons  []chart.HorizonAnalysis
	Agreement *chart.Agreement
	// Watch is what to observe after a decision with a direction, set by
	// AnalyseAsset.
	Watch *chart.Watch
	// Outdated is set by AnalyseAsset when the market misses sessions before
	// the day asked for, as while the history import runs: the analysis does
	// not describe today. An asset that did not trade is not outdated.
	Outdated bool
}

// AnalyseAsset computes indicators, regime, IV Rank and calendar context.
type AnalyseAsset struct {
	transactor application.Transactor
	reader     market.Reader
	settings   settings.Repository
}

// NewAnalyseAsset wires the use case.
func NewAnalyseAsset(transactor application.Transactor, reader market.Reader, settings settings.Repository) *AnalyseAsset {
	return &AnalyseAsset{transactor, reader, settings}
}

// Execute returns ErrAssetNotFound when there are no prices. The date is a
// day in São Paulo, such as calendar.Today.
func (uc *AnalyseAsset) Execute(ctx context.Context, ticker string, date time.Time) (Analysis, error) {
	var bars []market.AssetBar
	var values map[string]string
	var newest time.Time
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		if bars, err = uc.reader.Bars(ctx, ticker, date, HorizonBars); err != nil {
			return err
		}
		if newest, err = uc.reader.LastSession(ctx); err != nil {
			return err
		}
		values, err = uc.settings.All(ctx)
		return err
	})
	if err != nil {
		return Analysis{}, err
	}
	if len(bars) == 0 {
		return Analysis{}, market.ErrAssetNotFound
	}
	thresholds := settings.Values(values).Thresholds()
	a := Analyse(bars[max(0, len(bars)-AnalysedBars):], thresholds)
	a.Bracket = strategy.BracketOf(a.VolatilityRank, settings.Values(values).Rules())
	a.Horizons, a.Agreement = ReadHorizons(bars)
	if a.Chart != nil {
		a.Watch = chart.WatchOf(adjusted(bars), *a.Chart, a.Horizons, thresholds)
	}
	a.Outdated = market.Outdated(newest, date)
	return a, nil
}

// ReadHorizons reads the horizons of the bars, adjusted for splits, and how
// they agree.
func ReadHorizons(bars []market.AssetBar) ([]chart.HorizonAnalysis, *chart.Agreement) {
	prices := adjusted(bars)
	horizons := chart.Horizons(prices)
	if len(horizons) == 0 {
		return nil, nil
	}
	agreement := chart.Agree(horizons, prices[len(prices)-1].Close)
	return horizons, &agreement
}

// adjusted are the prices of the bars, adjusted for splits.
func adjusted(bars []market.AssetBar) []chart.Bar {
	prices := make([]chart.Bar, len(bars))
	for i, b := range bars {
		prices[i] = b.Bar
	}
	return chart.Adjusted(prices)
}

// Analyse describes the last of the given bars, of which there must be one.
func Analyse(bars []market.AssetBar, thresholds chart.Thresholds) Analysis {
	last := bars[len(bars)-1]
	prices := make([]chart.Bar, len(bars))
	var volatilities []float64
	for i, b := range bars {
		prices[i] = b.Bar
		if b.Volatility != nil {
			volatilities = append(volatilities, *b.Volatility)
		}
	}
	prices = chart.Adjusted(prices)
	a := Analysis{Ticker: last.Ticker, Date: last.Date, Close: last.Close, Sessions: len(prices),
		Volatility: last.Volatility, Calendar: calendar.ContextOf(last.Date)}
	if found, ok := chart.Analyse(prices, thresholds); ok {
		a.Chart = &found
	}
	if last.Volatility != nil {
		if rank, ok := pricing.Rank(volatilities); ok {
			a.VolatilityRank = &rank
		}
	}
	return a
}
