package jobs_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/jobs"
)

func TestDue(t *testing.T) {
	zone := time.FixedZone("-03", -3*60*60)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, zone) }
	schedule := jobs.Schedule{RatesAt: 9*time.Hour + 30*time.Minute, PricesAt: 21 * time.Hour, QuotesEvery: 15 * time.Minute, HistoryYears: 2}
	friday := calendar.Date(2026, 12, 18)
	rates := jobs.Slot{Job: jobs.Rates, Date: friday, At: at(18, 9, 30)}
	// The last version of PR appears after midnight, so it is read in the morning.
	report := jobs.Slot{Job: jobs.B3PriceReport, Date: calendar.Date(2026, 12, 17), At: at(18, 9, 30)}
	funds := jobs.Slot{Job: jobs.Fundamentals, Date: friday, At: at(18, 9, 30)}
	premiums := jobs.Slot{Job: jobs.B3Premiums, Date: friday, At: at(18, 21, 0)}
	prices := jobs.Slot{Job: jobs.DailyPrices, Date: friday, At: at(18, 21, 0)}
	intraday := jobs.Slot{Job: jobs.Intraday, Date: friday, At: at(18, 21, 30)}
	signals := jobs.Slot{Job: jobs.Signals, Date: friday, At: at(18, 21, 30)}
	// The watchlists wait for the signals and the ideas.
	watchlists := jobs.Slot{Job: jobs.Watch, Date: friday, At: at(18, 22, 0)}
	swings := jobs.Slot{Job: jobs.SwingIdeas, Date: friday, At: at(18, 22, 0)}
	for name, tt := range map[string]struct {
		now      time.Time
		schedule jobs.Schedule
		want     []jobs.Slot
	}{
		"early":      {at(18, 9, 29), schedule, nil},
		"morning":    {at(18, 9, 30), schedule, []jobs.Slot{rates, report, funds}},
		"trading":    {at(18, 14, 37), schedule, []jobs.Slot{rates, report, funds, {Job: jobs.DelayedQuotes, Date: friday, At: at(18, 14, 30)}}},
		"quotes off": {at(18, 14, 37), jobs.Schedule{RatesAt: schedule.RatesAt, PricesAt: schedule.PricesAt}, []jobs.Slot{rates, report, funds}},
		"late evening": {at(18, 23, 59), schedule, []jobs.Slot{rates, report, funds, prices, premiums, {Job: jobs.Scenarios, Date: friday, At: at(18, 21, 30)}, signals, intraday, watchlists, swings,
			{Job: jobs.History, Date: calendar.Date(2024, 12, 18), At: at(18, 21, 30)}}},
		"history off": {at(18, 23, 59), jobs.Schedule{RatesAt: schedule.RatesAt, PricesAt: schedule.PricesAt},
			[]jobs.Slot{rates, report, funds, prices, premiums, {Job: jobs.Scenarios, Date: friday, At: at(18, 21, 30)}, signals, intraday, watchlists, swings}},
		"all history": {at(18, 23, 59), jobs.Schedule{RatesAt: schedule.RatesAt, PricesAt: schedule.PricesAt, HistoryYears: 40},
			[]jobs.Slot{rates, report, funds, prices, premiums, {Job: jobs.Scenarios, Date: friday, At: at(18, 21, 30)}, signals, intraday, watchlists, swings,
				{Job: jobs.History, Date: jobs.FirstSession, At: at(18, 21, 30)}}},
		"monday": {at(21, 9, 30), schedule, []jobs.Slot{{Job: jobs.Rates, Date: calendar.Date(2026, 12, 21), At: at(21, 9, 30)},
			{Job: jobs.B3PriceReport, Date: friday, At: at(21, 9, 30)}}},
		"saturday": {at(19, 23, 0), schedule, nil},
		"holiday":  {at(25, 23, 0), schedule, nil},
	} {
		if got := tt.schedule.Due(tt.now); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}

func TestFailuresAreRetriedLater(t *testing.T) {
	now := time.Date(2026, 12, 18, 21, 0, 0, 0, time.UTC)
	run := jobs.NewRun(jobs.Rates, calendar.Date(2026, 12, 18), jobs.BySchedule, "urn:b3lab:system", now)
	for attempt := 1; attempt < jobs.MaxAttempts; attempt++ {
		run.Attempts = attempt
		run.Fail("late", now)
		if run.Status != jobs.Waiting || !run.RunAfter.Equal(now.Add(time.Duration(attempt)*15*time.Minute)) || run.FinishedAt != nil {
			t.Fatalf("attempt %d: %+v", attempt, run)
		}
	}
	run.Attempts = jobs.MaxAttempts
	run.Fail("late", now)
	if run.Status != jobs.Failed || run.FinishedAt == nil || run.Error != "late" {
		t.Errorf("last attempt: %+v", run)
	}
	run.Attempts = 1
	run.GiveUp("no tickers", now)
	if run.Status != jobs.Failed || run.FinishedAt == nil || run.Error != "no tickers" {
		t.Errorf("given up: %+v", run)
	}
	run.Succeed(3, now)
	if run.Status != jobs.Succeeded || *run.Records != 3 || run.Error != "" {
		t.Errorf("success: %+v", run)
	}
}

func TestCheckDate(t *testing.T) {
	today := calendar.Date(2026, 12, 18)
	for _, tt := range []struct {
		job  jobs.Name
		date time.Time
		want error
	}{
		{jobs.DailyPrices, today, nil},
		{jobs.DailyPrices, calendar.Date(2026, 12, 13), jobs.ErrInvalidDate},
		{jobs.DailyPrices, calendar.Date(2026, 12, 21), jobs.ErrInvalidDate},
		{jobs.Rates, calendar.Date(2026, 12, 13), nil},
		{jobs.DelayedQuotes, today, nil},
		{jobs.DelayedQuotes, calendar.Date(2026, 12, 17), jobs.ErrInvalidDate},
		{jobs.History, calendar.Date(2025, 12, 1), nil},
		{jobs.History, today, jobs.ErrInvalidDate},
		{jobs.History, calendar.Date(2021, 12, 17), nil},
		{jobs.History, jobs.FirstSession, nil},
		{jobs.History, jobs.FirstSession.AddDate(0, 0, -1), jobs.ErrInvalidDate},
		{jobs.YearlyPrices, calendar.Date(2025, 1, 1), nil},
		{jobs.YearlyPrices, calendar.Date(1998, 1, 1), nil},
		{jobs.YearlyPrices, calendar.Date(1997, 1, 1), jobs.ErrInvalidDate},
		{jobs.YearlyPrices, calendar.Date(2026, 1, 1), jobs.ErrInvalidDate}, // the year is not over
		{jobs.YearlyPrices, calendar.Date(2025, 3, 1), jobs.ErrInvalidDate},
		{jobs.B3Premiums, today, nil},
		{jobs.B3PriceReport, calendar.Date(2026, 12, 13), jobs.ErrInvalidDate},
		{jobs.B3PriceReport, calendar.Date(2026, 12, 21), jobs.ErrInvalidDate},
		{jobs.Intraday, today, nil},
		{jobs.Fundamentals, calendar.Date(2026, 12, 13), nil},
		{jobs.Fundamentals, today.AddDate(0, 0, 1), jobs.ErrInvalidDate},
		{jobs.Fundamentals, calendar.Date(2025, 1, 1), nil},
		// The import reads the statements of the year of the date and the five
		// before it: an old date fills nothing the screener uses.
		{jobs.Fundamentals, calendar.Date(2024, 12, 31), jobs.ErrInvalidDate},
		{jobs.Fundamentals, calendar.Date(2010, 1, 1), jobs.ErrInvalidDate},
		{jobs.Intraday, calendar.Date(2026, 12, 13), jobs.ErrInvalidDate},
		{"nope", today, jobs.ErrUnknownJob},
	} {
		if err := jobs.CheckDate(tt.job, tt.date, today); !errors.Is(err, tt.want) {
			t.Errorf("%s for %s: %v, want %v", tt.job, tt.date.Format(time.DateOnly), err, tt.want)
		}
	}
}

func TestErrorsAreCut(t *testing.T) {
	run := jobs.NewRun(jobs.Rates, calendar.Date(2026, 12, 18), jobs.ByHand, "urn:b3lab:system", time.Now())
	run.Fail(strings.Repeat("ç", jobs.MaxErrorLength+1), time.Now())
	if run.Error != strings.Repeat("ç", jobs.MaxErrorLength) {
		t.Errorf("error has %d bytes", len(run.Error))
	}
}

func TestHistoryStart(t *testing.T) {
	today := calendar.Date(2026, 12, 22)
	if got := jobs.HistoryStart(today, 5); !got.Equal(calendar.Date(2021, 12, 22)) {
		t.Errorf("5 years: %v", got)
	}
	if got := jobs.HistoryStart(today, jobs.MaxHistoryYears); !got.Equal(jobs.FirstSession) {
		t.Errorf("all: %v", got)
	}
}

// A year of prices with options takes longer than the other jobs.
func TestTimeout(t *testing.T) {
	// The first fundamentals run reads every archive since 2010, about 600 MB.
	if jobs.Timeout(jobs.Fundamentals) < time.Hour || jobs.Timeout(jobs.Fundamentals) >= jobs.StaleAfter {
		t.Errorf("fundamentals timeout %v", jobs.Timeout(jobs.Fundamentals))
	}
	if jobs.Timeout(jobs.DailyPrices) != 10*time.Minute || jobs.Timeout(jobs.YearlyPrices) != time.Hour {
		t.Errorf("timeouts %v and %v", jobs.Timeout(jobs.DailyPrices), jobs.Timeout(jobs.YearlyPrices))
	}
	for _, d := range jobs.Definitions() {
		if jobs.Timeout(d.Name) >= jobs.StaleAfter {
			t.Errorf("%s may run longer than a run is left alone", d.Name)
		}
	}
}

// A process that stops gives its run back, so that the next one continues at
// once and the attempt does not count.
func TestRelease(t *testing.T) {
	at := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	run := jobs.NewRun(jobs.YearlyPrices, calendar.Date(2020, 1, 1), jobs.ByHistory, "urn:b3lab:system", at)
	run.Status, run.Attempts, run.StartedAt = jobs.Running, 2, &at
	run.Release(at.Add(time.Minute))
	if run.Status != jobs.Waiting || run.Attempts != 1 || run.StartedAt != nil || !run.RunAfter.Equal(at.Add(time.Minute)) {
		t.Errorf("released %+v", run)
	}
}
