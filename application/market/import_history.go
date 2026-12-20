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
// import.
func (uc *ImportHistory) Execute(ctx context.Context, input ImportInput) (int, error) {
	now := uc.store.Clock.Now()
	today := calendar.Today(now)
	// The first session needs a rate too.
	if _, err := uc.rates.importPeriod(ctx, input.Date.AddDate(0, 0, -rateDays), today, input.Origin); err != nil {
		return 0, err
	}
	planned := 0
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
			if imported[date] || !calendar.IsSession(date) {
				continue
			}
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
