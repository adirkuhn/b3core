package market

import (
	"context"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
)

// ImportDailyPrices stores the trading of a session and values its options.
type ImportDailyPrices struct {
	source PriceSource
	store  Store
}

// NewImportDailyPrices wires the use case.
func NewImportDailyPrices(source PriceSource, store Store) *ImportDailyPrices {
	return &ImportDailyPrices{source, store}
}

// Execute returns the number of equities and options. It returns ErrNoRate
// when options cannot be valued yet.
func (uc *ImportDailyPrices) Execute(ctx context.Context, input ImportInput) (int, error) {
	day, err := uc.source.Daily(ctx, input.Date)
	if err != nil {
		return 0, err
	}
	err = uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		rate, err := uc.store.Writer.RateOn(ctx, day.Date)
		if err != nil {
			return err
		}
		day.Value(rate.Selic)
		if err := uc.store.Writer.SaveDay(ctx, day); err != nil {
			return err
		}
		event, err := events.NewDailyPricesImported(settings.SystemTenant, day.Date, len(day.Assets), len(day.Options),
			input.Origin, uc.store.Clock.Now())
		if err != nil {
			return err
		}
		return uc.store.Recorder.Record(ctx, event)
	})
	return len(day.Assets) + len(day.Options), err
}
