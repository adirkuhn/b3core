package market

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
)

// rateDays is how far each import looks back, to fill gaps.
const rateDays = 30

// ImportRates stores the risk-free rates.
type ImportRates struct {
	source RateSource
	store  Store
}

// NewImportRates wires the use case.
func NewImportRates(source RateSource, store Store) *ImportRates { return &ImportRates{source, store} }

// Execute imports the 30 days up to the date and returns the number of rates.
func (uc *ImportRates) Execute(ctx context.Context, input ImportInput) (int, error) {
	return uc.importPeriod(ctx, input.Date.AddDate(0, 0, -rateDays), input.Date, input.Origin)
}

// maxPeriod is the longest period that the Central Bank answers at once.
const maxPeriod = 10

// importPeriod imports a period of any length, in pieces that the Central
// Bank answers.
func (uc *ImportRates) importPeriod(ctx context.Context, from, to time.Time, origin events.Origin) (int, error) {
	total := 0
	for start := from; !start.After(to); {
		end := start.AddDate(maxPeriod, 0, -1)
		if end.After(to) {
			end = to
		}
		n, err := uc.importPiece(ctx, start, end, origin)
		total += n
		if err != nil {
			return total, err
		}
		start = end.AddDate(0, 0, 1)
	}
	return total, nil
}

func (uc *ImportRates) importPiece(ctx context.Context, from, to time.Time, origin events.Origin) (int, error) {
	rates, err := uc.source.Rates(ctx, from, to)
	if err != nil || len(rates) == 0 {
		return 0, err
	}
	event, err := events.NewRatesImported(settings.SystemTenant, from, to, len(rates), origin, uc.store.Clock.Now())
	if err != nil {
		return 0, err
	}
	return len(rates), uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		if err := uc.store.Writer.SaveRates(ctx, rates); err != nil {
			return err
		}
		return uc.store.Recorder.Record(ctx, event)
	})
}
