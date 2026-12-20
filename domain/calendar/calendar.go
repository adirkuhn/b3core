// Package calendar knows the trading days of B3 and the events around them.
// Dates are midnight UTC and stand for a day in São Paulo.
package calendar

import "time"

// saoPaulo has had no daylight saving time since 2019.
var saoPaulo = time.FixedZone("America/Sao_Paulo", -3*60*60)

// Local returns a moment in São Paulo time.
func Local(t time.Time) time.Time { return t.In(saoPaulo) }

// Today returns the day in São Paulo at a moment.
func Today(now time.Time) time.Time { return Date(Local(now).Date()) }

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

// isHoliday reports a holiday of B3, which may fall on a weekend.
func isHoliday(d time.Time) bool {
	switch d.Sub(easter(d.Year())).Hours() / 24 {
	case -48, -47, -2, 60: // Carnival Monday and Tuesday, Good Friday, Corpus Christi
		return true
	}
	_, month, day := d.Date()
	switch month {
	case time.January:
		return day == 1
	case time.April:
		return day == 21
	case time.May:
		return day == 1
	case time.September:
		return day == 7
	case time.October:
		return day == 12
	case time.November:
		return day == 2 || day == 15 || day == 20 && d.Year() >= 2024
	case time.December:
		return day == 24 || day == 25 || day == 31
	default:
		return false
	}
}

// IsSession reports whether B3 trades on the day.
func IsSession(d time.Time) bool {
	return d.Weekday() != time.Saturday && d.Weekday() != time.Sunday && !isHoliday(d)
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

// SessionsBetween counts the trading days after from, up to and including to.
func SessionsBetween(from, to time.Time) int {
	n := 0
	for d := from.AddDate(0, 0, 1); !d.After(to); d = d.AddDate(0, 0, 1) {
		if IsSession(d) {
			n++
		}
	}
	return n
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
