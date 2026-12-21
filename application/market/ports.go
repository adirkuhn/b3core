// Package market contains the use cases for market data.
package market

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/market"
)

// PriceSource delivers the trading of a session, or market.ErrNotPublished.
type PriceSource interface {
	Daily(ctx context.Context, date time.Time) (market.Day, error)
}

// RateSource delivers the published risk-free rates of a period.
type RateSource interface {
	Rates(ctx context.Context, from, to time.Time) ([]market.Rate, error)
}

// QuoteSource delivers delayed prices, or market.ErrNotPublished.
type QuoteSource interface {
	Quote(ctx context.Context, ticker string) (market.DelayedQuote, error)
	// Today returns the prices of the latest session, oldest first.
	Today(ctx context.Context, ticker string) ([]market.MinutePrice, error)
}

// TradeSource delivers the candles of the given assets in a session, or
// market.ErrNotPublished.
type TradeSource interface {
	Intraday(ctx context.Context, date time.Time, tickers []string) ([]market.IntradayDay, error)
}

// Store is what every import needs to save its result.
type Store struct {
	Transactor application.Transactor
	Writer     market.Writer
	Recorder   events.Recorder
	Clock      application.Clock
}

// ImportInput names the day to import and who asked for it.
type ImportInput struct {
	Date   time.Time
	Origin events.Origin
}
