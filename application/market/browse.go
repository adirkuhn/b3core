package market

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// AssetDetail is an asset with its last bar and its delayed quote, if any.
type AssetDetail struct {
	market.AssetBar
	Quote *market.DelayedQuote
}

// Chain is the options of one expiry.
type Chain struct {
	Asset    market.AssetBar
	Expiries []time.Time
	Expiry   time.Time
	Options  []market.OptionQuote
}

// Browse reads market data. It belongs to no tenant, so the caller only has to
// be logged in.
type Browse struct {
	transactor application.Transactor
	reader     market.Reader
}

// NewBrowse wires the use case.
func NewBrowse(transactor application.Transactor, reader market.Reader) *Browse {
	return &Browse{transactor, reader}
}

func read[T any](ctx context.Context, uc *Browse, find func(ctx context.Context) (T, error)) (T, error) {
	var found T
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		found, err = find(ctx)
		return err
	})
	return found, err
}

// Assets lists assets with their last bar.
func (uc *Browse) Assets(ctx context.Context, filter market.AssetFilter) ([]market.AssetBar, error) {
	return read(ctx, uc, func(ctx context.Context) ([]market.AssetBar, error) { return uc.reader.Assets(ctx, filter) })
}

// Asset returns one asset, or ErrAssetNotFound.
func (uc *Browse) Asset(ctx context.Context, ticker string) (AssetDetail, error) {
	return read(ctx, uc, func(ctx context.Context) (AssetDetail, error) {
		asset, err := uc.reader.Asset(ctx, ticker)
		if err != nil {
			return AssetDetail{}, err
		}
		quote, err := uc.reader.Quote(ctx, ticker)
		return AssetDetail{asset, quote}, err
	})
}

// Bars returns the last sessions up to a date, joined into the interval, or
// ErrAssetNotFound. The limit counts sessions, before they are joined. With
// adjusted, the sessions before each split or grouping are divided by its
// ratio before they are joined.
func (uc *Browse) Bars(ctx context.Context, ticker string, to time.Time, limit int, interval chart.Interval, adjusted bool) ([]market.AssetBar, error) {
	bars, err := read(ctx, uc, func(ctx context.Context) ([]market.AssetBar, error) {
		if _, err := uc.reader.Asset(ctx, ticker); err != nil {
			return nil, err
		}
		return uc.reader.Bars(ctx, ticker, to, limit)
	})
	if adjusted && len(bars) > 0 {
		prices := make([]chart.Bar, len(bars))
		for i, b := range bars {
			prices[i] = b.Bar
		}
		prices, _ = chart.Adjust(prices)
		for i := range bars {
			bars[i].Bar = prices[i]
		}
	}
	return market.ResampleBars(bars, interval), err
}

// maxIntradayBars limits an answer to about five weeks of five minutes.
const maxIntradayBars = 2600

// minutesPerSession is the shortest trading day, so that enough sessions are read.
const minutesPerSession = 420

// Intraday returns the candles of the last sessions up to a date, joined into
// the given minutes, or ErrAssetNotFound. The newest candles win over the limit
// of an answer.
func (uc *Browse) Intraday(ctx context.Context, ticker string, to time.Time, sessions, minutes int) ([]market.IntradayBar, error) {
	bars, err := read(ctx, uc, func(ctx context.Context) ([]market.IntradayBar, error) {
		if _, err := uc.reader.Asset(ctx, ticker); err != nil {
			return nil, err
		}
		return uc.reader.IntradayBars(ctx, ticker, to, min(sessions, maxIntradayBars*minutes/minutesPerSession+1))
	})
	joined := market.JoinIntraday(bars, minutes)
	return joined[max(0, len(joined)-maxIntradayBars):], err
}

// Chain returns the options of an expiry. A zero expiry means the next one.
func (uc *Browse) Chain(ctx context.Context, ticker string, expiry time.Time) (Chain, error) {
	return read(ctx, uc, func(ctx context.Context) (Chain, error) {
		asset, err := uc.reader.Asset(ctx, ticker)
		if err != nil {
			return Chain{}, err
		}
		chain := Chain{Asset: asset, Expiry: expiry}
		if chain.Expiries, err = uc.reader.Expiries(ctx, ticker); err != nil {
			return Chain{}, err
		}
		if expiry.IsZero() {
			for _, e := range chain.Expiries {
				if e.After(asset.Date) { // options that expire on the day have no value left
					chain.Expiry = e
					break
				}
			}
			if chain.Expiry.IsZero() {
				return chain, nil
			}
		}
		chain.Options, err = uc.reader.Chain(ctx, ticker, chain.Expiry)
		return chain, err
	})
}

// Option returns the last quote of an option, or ErrOptionNotFound.
func (uc *Browse) Option(ctx context.Context, ticker string, expiry time.Time) (market.OptionQuote, error) {
	return read(ctx, uc, func(ctx context.Context) (market.OptionQuote, error) { return uc.reader.Option(ctx, ticker, expiry) })
}
