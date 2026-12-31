package signal_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

func dayOf(t time.Time) string { return t.Format(time.DateOnly) }

// hours builds sessions of hourly bars, each ranging pct of its close.
func hours(first time.Time, sessions, bars int, pct float64) []market.Bar {
	var out []market.Bar
	for d := range sessions {
		day := first.AddDate(0, 0, d)
		for h := range bars {
			close := market.Points(100000)
			half := market.Points(pct / 100 * 100000 / 2)
			out = append(out, market.Bar{Start: day.Add(time.Duration(h) * time.Hour), Frame: market.H1,
				Open: close, High: close + half, Low: close - half, Close: close})
		}
	}
	return out
}

var monday = time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)

func TestTheRegimeIsTheMeanRangeOfTheLastSessions(t *testing.T) {
	bars := hours(monday, 12, 9, 2)
	got, ok := signal.RegimeRange(bars, dayOf, "2026-03-20", 10)
	if !ok || math.Abs(got-2) > 1e-9 {
		t.Errorf("RegimeRange() = %v %v, want 2%%", got, ok)
	}
	calm := append(hours(monday, 2, 9, 3), hours(monday.AddDate(0, 0, 2), 10, 9, 1.2)...)
	if got, ok := signal.RegimeRange(calm, dayOf, "2026-03-20", 10); !ok || math.Abs(got-1.2) > 1e-9 {
		t.Errorf("RegimeRange() = %v %v, want only the last 10 sessions, 1.2%%", got, ok)
	}
}

func TestTheRegimeLeavesTodayAndShortSessionsOut(t *testing.T) {
	bars := append(hours(monday, 10, 9, 2), hours(monday.AddDate(0, 0, 10), 1, 9, 9)...)
	if got, ok := signal.RegimeRange(bars, dayOf, "2026-03-12", 10); !ok || math.Abs(got-2) > 1e-9 {
		t.Errorf("RegimeRange() = %v %v, want today's 9%% left out", got, ok)
	}
	short := append(hours(monday, 10, 9, 2), hours(monday.AddDate(0, 0, 10), 1, 5, 9)...)
	if got, ok := signal.RegimeRange(short, dayOf, "2026-03-20", 10); !ok || math.Abs(got-2) > 1e-9 {
		t.Errorf("RegimeRange() = %v %v, want a session of 5 bars skipped", got, ok)
	}
}

func TestTheRegimeNeedsAllItsSessions(t *testing.T) {
	if _, ok := signal.RegimeRange(hours(monday, 9, 9, 2), dayOf, "2026-03-20", 10); ok {
		t.Error("9 sessions gave a regime of 10")
	}
	if _, ok := signal.RegimeRange(nil, dayOf, "2026-03-20", 10); ok {
		t.Error("no bars gave a regime")
	}
}
