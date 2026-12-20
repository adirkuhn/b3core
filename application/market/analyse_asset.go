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
)

// analysedBars covers the longest average and the window of the IV Rank.
const analysedBars = 300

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
	Calendar       calendar.Context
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

// Execute returns ErrAssetNotFound when there are no prices.
func (uc *AnalyseAsset) Execute(ctx context.Context, ticker string, date time.Time) (Analysis, error) {
	var bars []market.AssetBar
	var values map[string]string
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		if bars, err = uc.reader.Bars(ctx, ticker, date, analysedBars); err != nil {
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
	return Analyse(bars, settings.Values(values).Thresholds()), nil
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
	prices = chart.SinceCorporateAction(prices)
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
