package market

import (
	"context"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// ImportHistory loads the rates since a date and plans the import of every
// missing session.
type ImportHistory struct {
	rates    *ImportRates
	runs     jobs.Repository
	settings settings.Repository
	store    Store
}

// NewImportHistory wires the use case.
func NewImportHistory(rates *ImportRates, runs jobs.Repository, settings settings.Repository, store Store) *ImportHistory {
	return &ImportHistory{rates, runs, settings, store}
}

// historyFiles are the files of B3 that the history completes besides the
// daily prices.
var historyFiles = []struct {
	job  jobs.Name
	file market.ReferenceFile
}{{jobs.B3Premiums, market.PremiumFile}, {jobs.B3PriceReport, market.PriceReport}, {jobs.Intraday, market.TradeFile}}

// recentYears is how many years before the current one are read from the
// daily files. Older years come from one annual file each.
const recentYears = 1

// Execute returns the number of planned runs. Today is left to the daily
// imports. The schedule calls it every session, so with nothing missing it
// downloads nothing.
func (uc *ImportHistory) Execute(ctx context.Context, input ImportInput) (int, error) {
	now := uc.store.Clock.Now()
	today := calendar.Today(now)
	from := input.Date
	if from.Before(jobs.FirstSession) {
		from = jobs.FirstSession
	}
	missing := map[jobs.Name][]time.Time{}
	err := uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.settings.All(ctx)
		if err != nil {
			return err
		}
		options := settings.Values(values).OptionsSince(today)
		sessions, err := uc.store.Writer.SessionsSince(ctx, from)
		if err != nil {
			return err
		}
		years, err := uc.runs.Done(ctx, jobs.YearlyPrices, calendar.Date(from.Year(), time.January, 1))
		if err != nil {
			return err
		}
		missing[jobs.YearlyPrices], missing[jobs.DailyPrices] = byYear(missingSessions(from, today, sessions), today, years)
		for _, f := range historyFiles {
			start := latest(from, f.file.FirstSession())
			if f.job == jobs.Intraday {
				start = latest(start, calendar.SessionsBefore(today, market.IntradaySessions)) // older trades are no longer online
			} else {
				start = latest(start, options) // the files describe options
			}
			sessions, err := uc.store.Writer.FileSessionsSince(ctx, f.file, start)
			if err != nil {
				return err
			}
			missing[f.job] = missingSessions(start, today, sessions)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	// Options are valued with the rate of their day, so the first missing
	// prices need a rate too.
	if first, ok := firstMissing(missing[jobs.YearlyPrices], missing[jobs.DailyPrices]); ok {
		if _, err := uc.rates.importPeriod(ctx, latest(first, from).AddDate(0, 0, -rateDays), today, input.Origin); err != nil {
			return 0, err
		}
	}
	planned := 0
	err = uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		// Prices first, because the files add to what they store.
		for _, job := range []jobs.Name{jobs.YearlyPrices, jobs.DailyPrices, jobs.B3Premiums, jobs.B3PriceReport, jobs.Intraday} {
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

// byYear splits missing sessions into the first days of old years, which an
// annual file completes unless it has already, and recent sessions.
func byYear(sessions []time.Time, today time.Time, done []time.Time) (years, recent []time.Time) {
	for _, date := range sessions {
		if date.Year() >= today.Year()-recentYears {
			recent = append(recent, date)
			continue
		}
		year := calendar.Date(date.Year(), time.January, 1)
		if !slices.ContainsFunc(done, year.Equal) && !slices.ContainsFunc(years, year.Equal) {
			years = append(years, year)
		}
	}
	return years, recent
}

func firstMissing(lists ...[]time.Time) (time.Time, bool) {
	var first time.Time
	for _, list := range lists {
		if len(list) > 0 && (first.IsZero() || list[0].Before(first)) {
			first = list[0]
		}
	}
	return first, !first.IsZero()
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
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
