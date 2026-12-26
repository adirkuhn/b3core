package fundamentals

import (
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
)

// Release is when the CVM first received the statements of a period of a
// company: the day its results were made public.
type Release struct {
	CNPJ      string
	PeriodEnd time.Time
	Received  time.Time
}

// NextRelease estimates when a company makes public the results of its next
// quarter or year: on the same day as the same period a year before, or the
// next session. Only what was received by the day counts. It is false
// without the period of the year before, or when that day has passed and
// the results are late.
func NextRelease(releases []Release, today time.Time) (time.Time, bool) {
	var last time.Time
	received := map[time.Time]time.Time{}
	for _, r := range releases {
		if r.Received.After(today) {
			continue
		}
		received[r.PeriodEnd] = r.Received
		if r.PeriodEnd.After(last) {
			last = r.PeriodEnd
		}
	}
	if last.IsZero() {
		return time.Time{}, false
	}
	next := quarterEnd(last, 3)
	before, ok := received[quarterEnd(next, -12)]
	if !ok {
		return time.Time{}, false
	}
	at := before.AddDate(1, 0, 0)
	if !calendar.IsSession(at) {
		at = calendar.NextSession(at)
	}
	if at.Before(today) {
		return time.Time{}, false
	}
	return at, true
}

// quarterEnd is the last day of the month some months after the month of a day.
func quarterEnd(d time.Time, months int) time.Time {
	first := calendar.Date(d.Year(), d.Month(), 1).AddDate(0, months+1, 0)
	return first.AddDate(0, 0, -1)
}
