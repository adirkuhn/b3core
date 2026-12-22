package market_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
)

func TestOutdated(t *testing.T) {
	monday, tuesday := calendar.Date(2026, 12, 21), calendar.Date(2026, 12, 22)
	friday := calendar.Date(2026, 12, 18)
	for _, tt := range []struct {
		name      string
		last, day time.Time
		want      bool
	}{
		{"the close of today", tuesday, tuesday, false},
		{"before the import of today", monday, tuesday, false},
		{"two sessions behind", friday, tuesday, true},
		{"on a Monday, the close of Friday", friday, monday, false},
		{"over a weekend", friday, calendar.Date(2026, 12, 20), false},
		{"after a holiday", calendar.Date(2026, 12, 23), calendar.Date(2026, 12, 28), false},
		{"a year behind", calendar.Date(2025, 1, 28), tuesday, true},
	} {
		if got := market.Outdated(tt.last, tt.day); got != tt.want {
			t.Errorf("%s: Outdated(%s, %s) = %v", tt.name, tt.last.Format("2006-01-02"), tt.day.Format("2006-01-02"), got)
		}
	}
}
