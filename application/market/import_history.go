package market

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/settings"
)

// ImportHistory loads the rates since a date and plans the import of every
// missing session.
type ImportHistory struct {
	rates *ImportRates
	runs  jobs.Repository
	store Store
}

// NewImportHistory wires the use case.
func NewImportHistory(rates *ImportRates, runs jobs.Repository, store Store) *ImportHistory {
	return &ImportHistory{rates, runs, store}
}

// Execute returns the number of planned sessions. Today is left to the daily
// import. The schedule calls it every session, so with nothing missing it
// downloads nothing.
func (uc *ImportHistory) Execute(ctx context.Context, input ImportInput) (int, error) {
	now := uc.store.Clock.Now()
	today := calendar.Today(now)
	var missing []time.Time
	err := uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		sessions, err := uc.store.Writer.SessionsSince(ctx, input.Date)
		if err != nil {
			return err
		}
		imported := make(map[time.Time]bool, len(sessions))
		for _, date := range sessions {
			imported[date] = true
		}
		for date := input.Date; date.Before(today); date = date.AddDate(0, 0, 1) {
			if !imported[date] && calendar.IsSession(date) {
				missing = append(missing, date)
			}
		}
		return nil
	})
	if err != nil || len(missing) == 0 {
		return 0, err
	}
	// The first missing session needs a rate too.
	if _, err := uc.rates.importPeriod(ctx, missing[0].AddDate(0, 0, -rateDays), today, input.Origin); err != nil {
		return 0, err
	}
	planned := 0
	err = uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		for _, date := range missing {
			added, err := uc.runs.Add(ctx, jobs.NewRun(jobs.DailyPrices, date, jobs.ByHistory, input.Origin.ActorURI, now))
			if err != nil {
				return err
			}
			if added {
				planned++
			}
		}
		return nil
	})
	return planned, err
}
