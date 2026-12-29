package contract_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/contract"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.UTC) }

func TestExpiryIsTheWednesdayNearestThe15th(t *testing.T) {
	tests := []struct {
		year  int
		month time.Month
		want  time.Time
	}{
		{2026, time.December, day(2026, time.December, 16)}, // the 15th is a Tuesday
		{2027, time.February, day(2027, time.February, 17)}, // a Monday
		{2027, time.April, day(2027, time.April, 14)},       // a Thursday
		{2027, time.December, day(2027, time.December, 15)}, // a Wednesday
		{2027, time.August, day(2027, time.August, 18)},     // a Sunday
		{2027, time.October, day(2027, time.October, 13)},   // a Friday
	}
	for _, tt := range tests {
		got := contract.Expiry(tt.year, tt.month)
		if got.Year() != tt.want.Year() || got.YearDay() != tt.want.YearDay() {
			t.Errorf("Expiry(%d, %s) = %s, want %s", tt.year, tt.month, got.Format(time.DateOnly), tt.want.Format(time.DateOnly))
		}
	}
}

func TestCurrentRollsBeforeExpiry(t *testing.T) {
	tests := []struct {
		on   time.Time
		want string
	}{
		{day(2026, time.December, 1), "WINZ26"},
		{day(2026, time.December, 12), "WINZ26"},
		{day(2026, time.December, 13), "WING27"}, // 3 days before the 16th
		{day(2026, time.December, 29), "WING27"},
		{day(2027, time.January, 10), "WING27"},
		{day(2027, time.March, 1), "WINJ27"},
		{day(2027, time.December, 20), "WING28"},
	}
	for _, tt := range tests {
		if got := contract.Current(tt.on, 3); got != tt.want {
			t.Errorf("Current(%s) = %s, want %s", tt.on.Format(time.DateOnly), got, tt.want)
		}
	}
}
