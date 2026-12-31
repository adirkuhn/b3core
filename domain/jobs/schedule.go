package jobs

import (
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
)

// Trading hours, with the 15 minutes that the quotes are late.
const (
	firstQuote = 10*time.Hour + 15*time.Minute
	lastQuote  = 18*time.Hour + 15*time.Minute
)

// afterPrices is when the jobs start that need the daily prices. Sessions that were not imported by then
// follow on the next day.
const afterPrices = 30 * time.Minute

// Schedule tells when jobs run, in São Paulo time.
type Schedule struct {
	// RatesAt and PricesAt are the time since midnight.
	RatesAt  time.Duration
	PricesAt time.Duration
	// QuotesEvery is zero when delayed quotes are off.
	QuotesEvery time.Duration
	// HistoryYears is how far back missing sessions are imported, or zero.
	HistoryYears int
}

// Slot is a planned start of a job.
type Slot struct {
	Job  Name
	Date time.Time
	At   time.Time
}

// Due returns the slots of today that have begun. Asking again returns them
// again, so a process that was down catches up.
func (s Schedule) Due(now time.Time) []Slot {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	today := calendar.Date(now.Date())
	if !calendar.IsSession(today) {
		return nil
	}
	var due []Slot
	add := func(job Name, at time.Duration) {
		if slot := midnight.Add(at); !slot.After(now) {
			due = append(due, Slot{job, today, slot})
		}
	}
	add(Rates, s.RatesAt)
	// The last version of PR appears after midnight, so the morning reads the
	// report of the session before.
	if slot := midnight.Add(s.RatesAt); !slot.After(now) {
		due = append(due, Slot{B3PriceReport, calendar.PreviousSession(today), slot})
	}
	// The CVM updates its archives every day; a week is enough for the screener.
	if today.Weekday() == time.Friday {
		add(Fundamentals, s.RatesAt)
	}
	add(DailyPrices, s.PricesAt)
	add(B3Premiums, s.PricesAt)
	add(Scenarios, s.PricesAt+afterPrices)
	add(Signals, s.PricesAt+afterPrices)
	add(Intraday, s.PricesAt+afterPrices) // the candles are checked against the daily prices
	add(Watch, s.PricesAt+2*afterPrices)  // it waits for the signals and the ideas
	add(SwingIdeas, s.PricesAt+2*afterPrices)
	if s.HistoryYears > 0 {
		// The sessions it plans wait until all other runs are done.
		if slot := midnight.Add(s.PricesAt + afterPrices); !slot.After(now) {
			due = append(due, Slot{History, HistoryStart(today, s.HistoryYears), slot})
		}
	}
	if elapsed := now.Sub(midnight); s.QuotesEvery > 0 && elapsed >= firstQuote && elapsed <= lastQuote {
		add(DelayedQuotes, elapsed.Truncate(s.QuotesEvery)) // missed quotes are worthless
	}
	return due
}
