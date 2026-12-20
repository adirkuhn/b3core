package calendar_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
)

func day(text string) time.Time {
	d, err := time.Parse(time.DateOnly, text)
	if err != nil {
		panic(err)
	}
	return d
}

// B3 published 14 weekdays without trading for 2026 and 12 for 2027.
func TestWeekdaysWithoutTrading(t *testing.T) {
	for year, want := range map[int]int{2026: 14, 2027: 12} {
		got := 0
		for d := day("2026-01-01").AddDate(year-2026, 0, 0); d.Year() == year; d = d.AddDate(0, 0, 1) {
			if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday && !calendar.IsSession(d) {
				got++
			}
		}
		if got != want {
			t.Errorf("%d: %d closed weekdays, want %d", year, got, want)
		}
	}
}

func TestIsSession(t *testing.T) {
	for date, want := range map[string]bool{
		"2026-12-18": true, "2026-12-19": false, "2026-12-24": false, "2026-12-25": false, "2026-12-30": true, "2026-12-31": false,
		"2027-02-08": false, "2027-02-09": false, "2027-02-10": true, "2027-03-26": false, "2027-05-27": false, "2026-11-20": false,
		"2023-11-20": true, // a national holiday only since 2024
	} {
		if got := calendar.IsSession(day(date)); got != want {
			t.Errorf("IsSession(%s) = %v", date, got)
		}
	}
}

func TestSessionsBetween(t *testing.T) {
	for _, tt := range []struct {
		from, to string
		want     int
	}{{"2026-12-18", "2026-12-18", 0}, {"2026-12-18", "2026-12-21", 1}, {"2026-12-18", "2026-12-28", 4}, {"2026-12-21", "2026-12-18", 0}} {
		if got := calendar.SessionsBetween(day(tt.from), day(tt.to)); got != tt.want {
			t.Errorf("%s to %s = %d, want %d", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestNextExpiry(t *testing.T) {
	for date, want := range map[string]string{
		"2026-12-18": "2026-12-18", "2026-12-19": "2027-01-15", "2027-02-19": "2027-02-19",
		"2022-04-01": "2022-04-14", // the third Friday was Good Friday
	} {
		if got := calendar.NextExpiry(day(date)); !got.Equal(day(want)) {
			t.Errorf("NextExpiry(%s) = %s, want %s", date, got.Format(time.DateOnly), want)
		}
	}
}

func TestContext(t *testing.T) {
	got := calendar.ContextOf(day("2026-12-23"))
	want := calendar.Context{Date: day("2026-12-23"), Session: true, ISOWeek: 52, WeekOfMonth: 4, SessionsToExpiry: 13,
		CopomKnown: true, SessionsToCopom: 21, HolidayEve: true, YearEnd: true, BrazilElection: true, WorldCup: true, USElection: true}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if c := calendar.ContextOf(day("2027-02-05")); !c.Carnival || !c.HolidayEve || c.BrazilElection || c.YearEnd {
		t.Errorf("before Carnival = %+v", c)
	}
	if c := calendar.ContextOf(day("2028-07-03")); !c.Olympics || !c.USElection || !c.BrazilElection || c.WorldCup {
		t.Errorf("2028 = %+v", c)
	}
	for date, want := range map[string]int{"2027-01-25": 2, "2027-01-27": 0, "2027-01-28": 32} {
		if c := calendar.ContextOf(day(date)); !c.CopomKnown || c.SessionsToCopom != want {
			t.Errorf("%s: sessions to Copom = %d (%v), want %d", date, c.SessionsToCopom, c.CopomKnown, want)
		}
	}
	if c := calendar.ContextOf(day("2035-01-25")); c.CopomKnown {
		t.Errorf("2035: %+v, the dates are not published", c)
	}
}

func TestToday(t *testing.T) {
	if got := calendar.Today(time.Date(2026, 12, 19, 2, 59, 0, 0, time.UTC)); !got.Equal(day("2026-12-18")) {
		t.Errorf("Today() = %s", got)
	}
}
