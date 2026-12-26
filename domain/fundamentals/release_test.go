package fundamentals_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/fundamentals"
)

func TestTheNextReleaseFollowsTheSameQuarterOfTheYearBefore(t *testing.T) {
	releases := []fundamentals.Release{
		{CNPJ: "x", PeriodEnd: d(2025, 3, 31), Received: d(2025, 5, 7)},
		{CNPJ: "x", PeriodEnd: d(2025, 6, 30), Received: d(2025, 8, 6)},
		{CNPJ: "x", PeriodEnd: d(2025, 9, 30), Received: d(2025, 11, 5)},
		{CNPJ: "x", PeriodEnd: d(2025, 12, 31), Received: d(2026, 2, 25)},
		{CNPJ: "x", PeriodEnd: d(2026, 3, 31), Received: d(2026, 5, 6)},
		{CNPJ: "x", PeriodEnd: d(2026, 6, 30), Received: d(2026, 8, 5)},
	}
	third := append(releases[:6:6], fundamentals.Release{CNPJ: "x", PeriodEnd: d(2026, 9, 30), Received: d(2026, 11, 4)})
	cases := []struct {
		name     string
		releases []fundamentals.Release
		today    time.Time
		want     time.Time
		ok       bool
	}{
		{"the third quarter, a year after the one before", releases, d(2026, 9, 1), d(2026, 11, 5), true},
		{"the year, after the third quarter", third, d(2026, 11, 20), d(2027, 2, 25), true},
		{"late: due a while ago and not filed", releases, d(2026, 12, 20), time.Time{}, false},
		{"only what was received by the day counts", releases, d(2026, 5, 1), d(2026, 5, 7), true},
		{"nothing to go by", releases, d(2025, 4, 1), time.Time{}, false},
		{"no quarter of the year before", releases[4:], d(2026, 9, 1), time.Time{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := fundamentals.NextRelease(c.releases, c.today)
			if ok != c.ok || ok && !got.Equal(c.want) {
				t.Errorf("next = %s %v, want %s %v", got.Format(time.DateOnly), ok, c.want.Format(time.DateOnly), c.ok)
			}
		})
	}
	saturday := []fundamentals.Release{
		{CNPJ: "x", PeriodEnd: d(2025, 9, 30), Received: d(2025, 11, 8)},
		{CNPJ: "x", PeriodEnd: d(2026, 6, 30), Received: d(2026, 8, 5)},
	}
	if got, ok := fundamentals.NextRelease(saturday, d(2026, 10, 1)); !ok || !got.Equal(d(2026, 11, 9)) {
		t.Errorf("a release on a Sunday moves to the next session: %s %v", got.Format(time.DateOnly), ok)
	}
}
