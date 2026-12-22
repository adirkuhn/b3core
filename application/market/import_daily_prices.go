package market

import (
	"context"
	"errors"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// ImportDailyPrices stores the trading of a session and values its options.
type ImportDailyPrices struct {
	source   PriceSource
	settings settings.Repository
	store    Store
}

// NewImportDailyPrices wires the use case.
func NewImportDailyPrices(source PriceSource, settings settings.Repository, store Store) *ImportDailyPrices {
	return &ImportDailyPrices{source, settings, store}
}

// Execute returns the number of equities and options. It returns ErrNoRate
// when options cannot be valued yet.
func (uc *ImportDailyPrices) Execute(ctx context.Context, input ImportInput) (int, error) {
	day, err := uc.source.Daily(ctx, input.Date)
	if err != nil {
		return 0, err
	}
	var since time.Time
	err = uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.settings.All(ctx)
		since = settings.Values(values).OptionsSince(calendar.Today(uc.store.Clock.Now()))
		return err
	})
	if err != nil {
		return 0, err
	}
	return saveSession(ctx, uc.store, day, since, input.Origin, true)
}

// saveSession stores a session in its own transaction and returns its number
// of equities and options. A session before since keeps no options. Options
// need the rate of their day: without it, the session fails when the rate
// may still come, and its options stay without a value when it never will.
func saveSession(ctx context.Context, store Store, day market.Day, since time.Time, origin events.Origin, rateMayCome bool) (int, error) {
	if day.Date.Before(since) {
		day.Options = nil
	}
	err := store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		if len(day.Options) > 0 {
			rate, err := store.Writer.RateOn(ctx, day.Date)
			switch {
			case err == nil:
				day.Value(rate.Selic)
			case !errors.Is(err, market.ErrNoRate) || rateMayCome:
				return err
			}
		}
		if err := store.Writer.SaveDay(ctx, day); err != nil {
			return err
		}
		event, err := events.NewDailyPricesImported(settings.SystemTenant, day.Date, len(day.Assets), len(day.Options),
			origin, store.Clock.Now())
		if err != nil {
			return err
		}
		return store.Recorder.Record(ctx, event)
	})
	return len(day.Assets) + len(day.Options), err
}
