// Package calendar knows the trading days of B3 and the events around them.
// Dates are midnight UTC and stand for a day in São Paulo.
package calendar

import (
	"slices"
	"time"
)

// saoPaulo has had no daylight saving time since 2019.
var saoPaulo = time.FixedZone("America/Sao_Paulo", -3*60*60)

// Local returns a moment in São Paulo time.
func Local(t time.Time) time.Time { return t.In(saoPaulo) }

// Today returns the day in São Paulo at a moment.
func Today(now time.Time) time.Time { return Date(Local(now).Date()) }

// At returns the moment of a day that is some minutes after midnight in São Paulo.
func At(day time.Time, minute int) time.Time {
	year, month, date := day.Date()
	return time.Date(year, month, date, 0, minute, 0, 0, saoPaulo)
}

// Date returns the given day.
func Date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// easter uses the Meeus algorithm.
func easter(year int) time.Time {
	a, b, c := year%19, year/100, year%100
	d, e := b/4, b%4
	g := (8*b + 13) / 25
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month, day := (h+l-7*m+114)/31, (h+l-7*m+114)%31+1
	return Date(year, time.Month(month), day)
}

// holidays returns the holidays of B3 in a year, some of which may fall on a
// weekend.
func holidays(year int) []time.Time {
	e := easter(year)
	days := []time.Time{
		e.AddDate(0, 0, -48), e.AddDate(0, 0, -47), // Carnival Monday and Tuesday
		e.AddDate(0, 0, -2), // Good Friday
		e.AddDate(0, 0, 60), // Corpus Christi
		Date(year, time.January, 1), Date(year, time.April, 21), Date(year, time.May, 1), Date(year, time.September, 7),
		Date(year, time.October, 12), Date(year, time.November, 2), Date(year, time.November, 15),
		Date(year, time.December, 24), Date(year, time.December, 25), lastWeekday(year),
	}
	if year >= 2024 {
		days = append(days, Date(year, time.November, 20))
	}
	return days
}

// lastWeekday is the last day of the year from Monday to Friday, on which
// B3 does not trade.
func lastWeekday(year int) time.Time {
	d := Date(year, time.December, 31)
	for isWeekend(d) {
		d = d.AddDate(0, 0, -1)
	}
	return d
}

// isHoliday reports a holiday of B3, which may fall on a weekend.
func isHoliday(d time.Time) bool {
	for _, h := range holidays(d.Year()) {
		if h.Equal(d) {
			return true
		}
	}
	return false
}

func isWeekend(d time.Time) bool { return d.Weekday() == time.Saturday || d.Weekday() == time.Sunday }

// IsSession reports whether B3 trades on the day.
func IsSession(d time.Time) bool {
	return !isWeekend(d) && !isHoliday(d)
}

// NextSession returns the first trading day after the given one.
func NextSession(d time.Time) time.Time {
	for d = d.AddDate(0, 0, 1); !IsSession(d); d = d.AddDate(0, 0, 1) {
	}
	return d
}

// PreviousSession returns the last trading day before the given one.
func PreviousSession(d time.Time) time.Time {
	for d = d.AddDate(0, 0, -1); !IsSession(d); d = d.AddDate(0, 0, -1) {
	}
	return d
}

// SessionsBefore returns the trading day that is n sessions before the given day.
func SessionsBefore(d time.Time, n int) time.Time {
	for range n {
		d = PreviousSession(d)
	}
	return d
}

// SessionsAfter returns the session n sessions after d.
func SessionsAfter(d time.Time, n int) time.Time {
	for range n {
		d = NextSession(d)
	}
	return d
}

// SessionsBetween counts the trading days after from, up to and including to.
// Pricing asks it for every option it values, so within the listed years it
// counts weekdays and takes away the holidays on weekdays.
func SessionsBetween(from, to time.Time) int {
	if !to.After(from) {
		return 0
	}
	if from.Year() < firstListedYear || to.Year() > lastListedYear {
		n := 0
		for d := from.AddDate(0, 0, 1); !d.After(to); d = d.AddDate(0, 0, 1) {
			if IsSession(d) {
				n++
			}
		}
		return n
	}
	return weekdaysUntil(to) - weekdaysUntil(from) - (holidaysUntil(to) - holidaysUntil(from))
}

// Holidays on weekdays between these years are listed once, in order.
const firstListedYear, lastListedYear = 1980, 2100

var weekdayHolidays = listWeekdayHolidays()

func listWeekdayHolidays() []time.Time {
	var days []time.Time
	for year := firstListedYear; year <= lastListedYear; year++ {
		yearly := holidays(year)
		slices.SortFunc(yearly, time.Time.Compare)
		// Two holidays can fall on one day, such as Good Friday on Tiradentes.
		for _, h := range slices.CompactFunc(yearly, time.Time.Equal) {
			if !isWeekend(h) {
				days = append(days, h)
			}
		}
	}
	return days
}

// holidaysUntil counts the listed holidays up to and including the day.
func holidaysUntil(d time.Time) int {
	n, found := slices.BinarySearchFunc(weekdayHolidays, d, time.Time.Compare)
	if found {
		n++
	}
	return n
}

// weekdaysUntil counts the weekdays from an arbitrary Monday up to and
// including the day.
func weekdaysUntil(d time.Time) int {
	days := int(d.Sub(Date(1970, time.January, 5)).Hours()) / 24 // a Monday
	weeks, rest := days/7, days%7
	return weeks*5 + min(rest+1, 5)
}

// NextExpiry returns the monthly option expiry on or after the day: the third
// Friday, or the session before when B3 is closed.
func NextExpiry(d time.Time) time.Time {
	for month := Date(d.Year(), d.Month(), 1); ; month = month.AddDate(0, 1, 0) {
		toFriday := (int(time.Friday) - int(month.Weekday()) + 7) % 7
		expiry := month.AddDate(0, 0, toFriday+14)
		if !IsSession(expiry) {
			expiry = PreviousSession(expiry)
		}
		if !expiry.Before(d) {
			return expiry
		}
	}
}
