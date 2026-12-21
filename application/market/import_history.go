package market

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/market"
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

// historyFiles are the files of B3 that the history completes besides the
// daily prices.
var historyFiles = []struct {
	job  jobs.Name
	file market.ReferenceFile
}{{jobs.B3Premiums, market.PremiumFile}, {jobs.B3PriceReport, market.PriceReport}, {jobs.Intraday, market.TradeFile}}

// Execute returns the number of planned runs. Today is left to the daily
// imports. The schedule calls it every session, so with nothing missing it
// downloads nothing.
func (uc *ImportHistory) Execute(ctx context.Context, input ImportInput) (int, error) {
	now := uc.store.Clock.Now()
	today := calendar.Today(now)
	missing := map[jobs.Name][]time.Time{}
	err := uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		sessions, err := uc.store.Writer.SessionsSince(ctx, input.Date)
		if err != nil {
			return err
		}
		missing[jobs.DailyPrices] = missingSessions(input.Date, today, sessions)
		for _, f := range historyFiles {
			sessions, err := uc.store.Writer.FileSessionsSince(ctx, f.file, input.Date)
			if err != nil {
				return err
			}
			from := input.Date
			if first := calendar.SessionsBefore(today, market.IntradaySessions); f.job == jobs.Intraday && from.Before(first) {
				from = first // older trades are no longer online
			}
			missing[f.job] = missingSessions(from, today, sessions)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	// Options are valued with the rate of their day, so the first missing
	// prices need a rate too.
	if prices := missing[jobs.DailyPrices]; len(prices) > 0 {
		if _, err := uc.rates.importPeriod(ctx, prices[0].AddDate(0, 0, -rateDays), today, input.Origin); err != nil {
			return 0, err
		}
	}
	planned := 0
	err = uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		// Prices first, because the files add to what they store.
		for _, job := range []jobs.Name{jobs.DailyPrices, jobs.B3Premiums, jobs.B3PriceReport, jobs.Intraday} {
			for _, date := range missing[job] {
				added, err := uc.runs.Add(ctx, jobs.NewRun(job, date, jobs.ByHistory, input.Origin.ActorURI, now))
				if err != nil {
					return err
				}
				if added {
					planned++
				}
			}
		}
		return nil
	})
	return planned, err
}

// missingSessions returns the sessions from a date until before today that
// are not imported.
func missingSessions(from, today time.Time, imported []time.Time) []time.Time {
	done := make(map[time.Time]bool, len(imported))
	for _, date := range imported {
		done[date] = true
	}
	var missing []time.Time
	for date := from; date.Before(today); date = date.AddDate(0, 0, 1) {
		if !done[date] && calendar.IsSession(date) {
			missing = append(missing, date)
		}
	}
	return missing
}
