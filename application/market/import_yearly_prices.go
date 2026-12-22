package market

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// YearSource passes each session of a year to each, in order, or returns
// market.ErrNotPublished.
type YearSource interface {
	Year(ctx context.Context, year int, each func(market.Day) error) error
}

// ImportYearlyPrices stores the missing sessions of a year from its annual
// file, for the history before the daily files of B3.
type ImportYearlyPrices struct {
	source   YearSource
	settings settings.Repository
	store    Store
}

// NewImportYearlyPrices wires the use case.
func NewImportYearlyPrices(source YearSource, settings settings.Repository, store Store) *ImportYearlyPrices {
	return &ImportYearlyPrices{source, settings, store}
}

// Execute imports the year of the date and returns the number of equities and
// options. Each session is saved on its own, so that a run that stops keeps
// what it saved and the next one goes on from there.
func (uc *ImportYearlyPrices) Execute(ctx context.Context, input ImportInput) (int, error) {
	year := input.Date.Year()
	first := calendar.Date(year, time.January, 1)
	var since time.Time
	done := map[time.Time]bool{}
	err := uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.settings.All(ctx)
		if err != nil {
			return err
		}
		since = settings.Values(values).OptionsSince(calendar.Today(uc.store.Clock.Now()))
		sessions, err := uc.store.Writer.SessionsSince(ctx, first)
		for _, date := range sessions {
			done[date] = true
		}
		return err
	})
	if err != nil {
		return 0, err
	}
	records := 0
	err = uc.source.Year(ctx, year, func(day market.Day) error {
		if done[day.Date] {
			return nil
		}
		n, err := saveSession(ctx, uc.store, day, since, input.Origin, false)
		records += n
		return err
	})
	return records, err
}
