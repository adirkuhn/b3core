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
	premiums := jobs.Slot{Job: jobs.B3Premiums, Date: friday, At: at(18, 21, 0)}
	prices := jobs.Slot{Job: jobs.DailyPrices, Date: friday, At: at(18, 21, 0)}
	intraday := jobs.Slot{Job: jobs.Intraday, Date: friday, At: at(18, 21, 30)}
	for name, tt := range map[string]struct {
		now      time.Time
		schedule jobs.Schedule
		want     []jobs.Slot
	}{
		"early":      {at(18, 9, 29), schedule, nil},
		"morning":    {at(18, 9, 30), schedule, []jobs.Slot{rates, report}},
		"trading":    {at(18, 14, 37), schedule, []jobs.Slot{rates, report, {Job: jobs.DelayedQuotes, Date: friday, At: at(18, 14, 30)}}},
		"quotes off": {at(18, 14, 37), jobs.Schedule{RatesAt: schedule.RatesAt, PricesAt: schedule.PricesAt}, []jobs.Slot{rates, report}},
		"late evening": {at(18, 23, 59), schedule, []jobs.Slot{rates, report, prices, premiums, {Job: jobs.Scenarios, Date: friday, At: at(18, 21, 30)}, intraday,
			{Job: jobs.History, Date: calendar.Date(2024, 12, 18), At: at(18, 21, 30)}}},
		"history off": {at(18, 23, 59), jobs.Schedule{RatesAt: schedule.RatesAt, PricesAt: schedule.PricesAt},
			[]jobs.Slot{rates, report, prices, premiums, {Job: jobs.Scenarios, Date: friday, At: at(18, 21, 30)}, intraday}},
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
		{jobs.History, calendar.Date(2021, 12, 17), jobs.ErrInvalidDate},
		{jobs.B3Premiums, today, nil},
		{jobs.B3PriceReport, calendar.Date(2026, 12, 13), jobs.ErrInvalidDate},
		{jobs.B3PriceReport, calendar.Date(2026, 12, 21), jobs.ErrInvalidDate},
		{jobs.Intraday, today, nil},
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
