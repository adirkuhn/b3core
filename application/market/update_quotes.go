package market

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// maxTodayFailures is after how many failures the prices of today are left
// alone until the next update.
const maxTodayFailures = 3

// MaxWatchedOptions is how many options of followed entries a round quotes.
const MaxWatchedOptions = 100

// WatchedOptions finds the options in the latest ideas whose entry a user
// follows, in the system tenant.
type WatchedOptions interface {
	WatchedOptions(ctx context.Context, most int) ([]string, error)
}

// UpdateQuotes stores the delayed quotes of the configured assets and of the
// options of followed entries, and the prices of today of the assets.
type UpdateQuotes struct {
	source   QuoteSource
	settings settings.Repository
	store    Store
	options  WatchedOptions
	pause    time.Duration
}

// NewUpdateQuotes wires the use case. It pauses between two requests, so that
// the source is not flooded. options may be nil.
func NewUpdateQuotes(source QuoteSource, settings settings.Repository, store Store, options WatchedOptions, pause time.Duration) *UpdateQuotes {
	return &UpdateQuotes{source, settings, store, options, pause}
}

// Execute returns the number of quotes. It skips assets without a quote. The
// prices of today are an extra: without them the quotes are stored all the same.
func (uc *UpdateQuotes) Execute(ctx context.Context, input ImportInput) (int, error) {
	var tickers []string
	options := map[string]bool{}
	err := uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.settings.All(ctx)
		if err != nil {
			return err
		}
		tickers = settings.Values(values).QuotedTickers()
		if uc.options == nil {
			return nil
		}
		watched, err := uc.options.WatchedOptions(ctx, MaxWatchedOptions)
		for _, o := range watched {
			if !slices.Contains(tickers, o) {
				tickers = append(tickers, o)
				options[o] = true
			}
		}
		return err
	})
	if err != nil {
		return 0, err
	}
	if len(tickers) == 0 {
		return 0, fmt.Errorf("%w: delayed quotes are due, but %s lists no ticker", jobs.ErrMisconfigured, settings.QuotesTickers)
	}
	var quotes []market.DelayedQuote
	var days []market.IntradayDay
	failures := 0
	for i, ticker := range tickers {
		if i > 0 {
			if err := uc.wait(ctx); err != nil {
				return 0, err
			}
		}
		quote, err := uc.source.Quote(ctx, ticker)
		if errors.Is(err, market.ErrNotPublished) {
			continue
		}
		if err != nil {
			return 0, err
		}
		quotes = append(quotes, quote)
		if failures == maxTodayFailures || options[ticker] {
			continue
		}
		if err := uc.wait(ctx); err != nil {
			return 0, err
		}
		prices, err := uc.source.Today(ctx, ticker)
		switch {
		case err == nil:
			days = append(days, market.IntradayDay{Ticker: ticker, Bars: market.ProvisionalBars(prices)})
		case !errors.Is(err, market.ErrNotPublished):
			failures++
		}
	}
	if len(quotes) == 0 {
		return 0, nil
	}
	event, err := events.NewQuotesUpdated(settings.SystemTenant, input.Date, len(quotes), len(days), input.Origin, uc.store.Clock.Now())
	if err != nil {
		return 0, err
	}
	return len(quotes), uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		if err := uc.store.Writer.SaveQuotes(ctx, quotes); err != nil {
			return err
		}
		if len(days) > 0 {
			if err := uc.store.Writer.SaveProvisional(ctx, days); err != nil {
				return err
			}
		}
		return uc.store.Recorder.Record(ctx, event)
	})
}

// wait pauses between two requests.
func (uc *UpdateQuotes) wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(uc.pause):
		return nil
	}
}
