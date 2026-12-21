package market

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// completeShare is the share of matching assets from which on a session is
// complete. B3 publishes some files with holes, so the others are tried again.
const completeShare = 0.95

// ImportIntraday stores the candles of a session.
type ImportIntraday struct {
	source TradeSource
	store  Store
}

// NewImportIntraday wires the use case.
func NewImportIntraday(source TradeSource, store Store) *ImportIntraday {
	return &ImportIntraday{source, store}
}

// Execute returns the number of assets stored. An asset whose trades do not
// add up to its daily bar is left out, because its candles would be wrong.
func (uc *ImportIntraday) Execute(ctx context.Context, input ImportInput) (int, error) {
	daily, err := uc.daily(ctx, input.Date)
	if err != nil {
		return 0, err
	}
	tickers := make([]string, 0, len(daily))
	for ticker := range daily {
		tickers = append(tickers, ticker)
	}
	found, err := uc.source.Intraday(ctx, input.Date, tickers)
	if err != nil {
		return 0, err
	}
	var matching []market.IntradayDay
	for _, day := range found {
		if day.Matches(daily[day.Ticker]) {
			matching = append(matching, day)
		}
	}
	complete := float64(len(matching)) >= completeShare*float64(len(daily))
	err = uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		if err := uc.store.Writer.SaveIntraday(ctx, input.Date, matching, complete); err != nil {
			return err
		}
		event, err := events.NewIntradayImported(settings.SystemTenant, input.Date, len(matching), len(daily)-len(matching),
			input.Origin, uc.store.Clock.Now())
		if err != nil {
			return err
		}
		return uc.store.Recorder.Record(ctx, event)
	})
	return len(matching), err
}

// daily returns the bars of the session by ticker, or ErrNotPublished while
// the daily prices are missing.
func (uc *ImportIntraday) daily(ctx context.Context, date time.Time) (map[string]market.AssetBar, error) {
	var bars []market.AssetBar
	err := uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		bars, err = uc.store.Writer.AssetsOn(ctx, date)
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(bars) == 0 {
		return nil, market.ErrNotPublished
	}
	byTicker := make(map[string]market.AssetBar, len(bars))
	for _, b := range bars {
		byTicker[b.Ticker] = b
	}
	return byTicker, nil
}
