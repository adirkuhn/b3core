package market_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/settings"
)

// session is a day with one asset and one option on it.
func session(date time.Time) market.Day {
	return market.Day{Date: date,
		Assets: []market.AssetBar{{Asset: market.Asset{Ticker: "ABCD3", ISIN: "X"}, Bar: chart.Bar{Date: date, Close: 40}}},
		Options: []market.OptionQuote{{Ticker: "ABCDA400", UnderlyingISIN: "X", Date: date, Expiry: date.AddDate(0, 1, 0),
			Kind: pricing.Call, Strike: 40, Close: 1.5}}}
}

// The history keeps the options of the last years only, and a session without
// options needs no rate.
func TestImportDailyPricesLeavesOutOldOptions(t *testing.T) {
	old := calendar.Date(2020, 3, 2)
	w := &world{day: session(old), noRate: true}
	n, err := app.NewImportDailyPrices(w, stored{}, w.store()).Execute(t.Context(), app.ImportInput{Date: old, Origin: origin})
	if err != nil || n != 1 || w.savedDay == nil || len(w.savedDay.Options) != 0 || len(w.savedDay.Assets) != 1 {
		t.Errorf("n = %d, %v, saved %+v", n, err, w.savedDay)
	}
	kept := &world{day: session(old)}
	keep := stored{values: map[string]string{settings.OptionYears: "10"}}
	if n, err := app.NewImportDailyPrices(kept, keep, kept.store()).Execute(t.Context(), app.ImportInput{Date: old, Origin: origin}); err != nil || n != 2 ||
		kept.savedDay.Options[0].Valuation == nil {
		t.Errorf("kept: n = %d, %v, saved %+v", n, err, kept.savedDay)
	}
}

func TestImportYearlyPrices(t *testing.T) {
	first, second, third := calendar.Date(2020, 1, 2), calendar.Date(2020, 1, 3), calendar.Date(2020, 1, 6)
	w := &world{years: map[int][]market.Day{2020: {session(first), session(second), session(third)}}, sessions: []time.Time{first}}
	keep := stored{values: map[string]string{settings.OptionYears: "10"}}
	n, err := app.NewImportYearlyPrices(w, keep, w.store()).Execute(t.Context(), app.ImportInput{Date: calendar.Date(2020, 1, 1), Origin: origin})
	// The first session was imported already.
	if err != nil || n != 4 || len(w.savedDays) != 2 || !w.savedDays[0].Date.Equal(second) || !w.savedDays[1].Date.Equal(third) {
		t.Fatalf("n = %d, %v, saved %+v", n, err, w.savedDays)
	}
	if w.savedDays[0].Options[0].Valuation == nil {
		t.Error("options are not valued")
	}
	if !slices.Equal(w.events, []string{"market.daily_prices.imported", "market.daily_prices.imported"}) {
		t.Errorf("events = %v", w.events)
	}
}

func TestImportYearlyPricesWithoutOptionsOrRates(t *testing.T) {
	day := calendar.Date(2001, 7, 2)
	w := &world{years: map[int][]market.Day{2001: {session(day)}}, noRate: true}
	n, err := app.NewImportYearlyPrices(w, stored{}, w.store()).Execute(t.Context(), app.ImportInput{Date: calendar.Date(2001, 1, 1), Origin: origin})
	if err != nil || n != 1 || len(w.savedDays) != 1 || len(w.savedDays[0].Options) != 0 {
		t.Errorf("n = %d, %v, saved %+v", n, err, w.savedDays)
	}
	// Kept options of a day without a rate are stored without a value.
	keep := stored{values: map[string]string{settings.OptionYears: "30"}}
	kept := &world{years: map[int][]market.Day{2001: {session(day)}}, noRate: true}
	if n, err := app.NewImportYearlyPrices(kept, keep, kept.store()).Execute(t.Context(), app.ImportInput{Date: calendar.Date(2001, 1, 1), Origin: origin}); err != nil || n != 2 ||
		kept.savedDays[0].Options[0].Valuation != nil {
		t.Errorf("kept: n = %d, %v, saved %+v", n, err, kept.savedDays)
	}
	missing := &world{}
	if _, err := app.NewImportYearlyPrices(missing, stored{}, missing.store()).Execute(t.Context(), app.ImportInput{Date: calendar.Date(2001, 1, 1), Origin: origin}); !errors.Is(err, market.ErrNotPublished) {
		t.Errorf("missing year: %v", err)
	}
}

// Old years come from the annual files, one run each, and a year whose
// annual import succeeded is never planned again: the calendar does not know
// every old holiday. Option files start with the options that are kept.
func TestImportHistoryPlansOldYears(t *testing.T) {
	w := &world{rates: []market.Rate{{Date: friday, Selic: 0.1365}}, succeeded: []time.Time{calendar.Date(2021, 1, 1)}}
	from := calendar.Date(2019, 6, 3)
	if _, err := app.NewImportHistory(app.NewImportRates(w, w.store()), w, stored{}, w.store()).Execute(t.Context(),
		app.ImportInput{Date: from, Origin: origin}); err != nil {
		t.Fatal(err)
	}
	firsts := map[jobs.Name]time.Time{}
	var years []int
	for _, run := range w.planned {
		if run.Job == jobs.YearlyPrices {
			years = append(years, run.ReferenceDate.Year())
			if run.ReferenceDate.YearDay() != 1 {
				t.Errorf("year run on %v", run.ReferenceDate)
			}
		} else if _, ok := firsts[run.Job]; !ok {
			firsts[run.Job] = run.ReferenceDate
		}
	}
	if !slices.Equal(years, []int{2019, 2020, 2022, 2023, 2024}) {
		t.Errorf("years %v", years)
	}
	if !firsts[jobs.DailyPrices].Equal(calendar.Date(2025, 1, 2)) {
		t.Errorf("first daily session %v", firsts[jobs.DailyPrices])
	}
	for _, job := range []jobs.Name{jobs.B3Premiums, jobs.B3PriceReport} {
		if !firsts[job].Equal(calendar.Date(2024, 12, 23)) {
			t.Errorf("first %s %v", job, firsts[job])
		}
	}
	if len(w.periods) != 1 || !w.periods[0][0].Equal(from.AddDate(0, 0, -30)) {
		t.Errorf("rates of %v", w.periods)
	}
}

// The option files of B3 start in 2016 and 2018, and the Central Bank answers
// at most ten years at once.
func TestImportHistoryOfAllYears(t *testing.T) {
	w := &world{rates: []market.Rate{{Date: friday, Selic: 0.1365}}}
	all := stored{values: map[string]string{settings.OptionYears: "40"}}
	if _, err := app.NewImportHistory(app.NewImportRates(w, w.store()), w, all, w.store()).Execute(t.Context(),
		app.ImportInput{Date: jobs.FirstSession, Origin: origin}); err != nil {
		t.Fatal(err)
	}
	firsts := map[jobs.Name]time.Time{}
	for _, run := range w.planned {
		if _, ok := firsts[run.Job]; !ok {
			firsts[run.Job] = run.ReferenceDate
		}
	}
	if !firsts[jobs.B3Premiums].Equal(market.PremiumFile.FirstSession()) || !firsts[jobs.B3PriceReport].Equal(market.PriceReport.FirstSession()) ||
		!firsts[jobs.YearlyPrices].Equal(calendar.Date(1998, 1, 1)) {
		t.Errorf("first runs %v", firsts)
	}
	if len(w.periods) != 3 || !w.periods[0][0].Equal(jobs.FirstSession.AddDate(0, 0, -30)) || !w.periods[2][1].Equal(calendar.Date(2026, 12, 22)) {
		t.Fatalf("rates of %v", w.periods)
	}
	for i, p := range w.periods {
		if p[1].After(p[0].AddDate(10, 0, 0)) || i > 0 && !p[0].Equal(w.periods[i-1][1].AddDate(0, 0, 1)) {
			t.Errorf("period %d: %v", i, p)
		}
	}
}
