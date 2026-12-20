package calendar

import "time"

// copom lists the days on which the Central Bank announces the Selic rate. It
// publishes them once a year. Add the new dates here.
var copom = []time.Time{
	Date(2026, 1, 28), Date(2026, 3, 18), Date(2026, 4, 29), Date(2026, 6, 17),
	Date(2026, 8, 5), Date(2026, 9, 16), Date(2026, 11, 4), Date(2026, 12, 9),
	Date(2027, 1, 27), Date(2027, 3, 17), Date(2027, 4, 28), Date(2027, 6, 16),
	Date(2027, 8, 4), Date(2027, 9, 22), Date(2027, 10, 27), Date(2027, 12, 8),
}

// Context describes what is special about a day.
type Context struct {
	Date             time.Time
	Session          bool
	ISOWeek          int
	WeekOfMonth      int
	SessionsToExpiry int
	// HolidayEve is the last session before a weekday without trading.
	HolidayEve bool
	// Carnival covers the week before and the week of Carnival.
	Carnival bool
	// YearEnd covers 15 December to 5 January.
	YearEnd bool
	// CopomKnown is false when the next meeting is not published yet.
	CopomKnown      bool
	SessionsToCopom int
	// Years with national or municipal elections in Brazil.
	BrazilElection bool
	// Years with presidential or congressional elections in the US.
	USElection bool
	WorldCup   bool
	Olympics   bool
}

// ContextOf returns the context of a day.
func ContextOf(d time.Time) Context {
	_, week := d.ISOWeek()
	firstWeekday := (int(Date(d.Year(), d.Month(), 1).Weekday()) + 6) % 7 // Monday is 0
	toCarnival := easter(d.Year()).AddDate(0, 0, -47).Sub(d).Hours() / 24
	even := d.Year()%2 == 0
	c := Context{
		Date:             d,
		Session:          IsSession(d),
		ISOWeek:          week,
		WeekOfMonth:      (d.Day()-1+firstWeekday)/7 + 1,
		SessionsToExpiry: SessionsBetween(d, NextExpiry(d)),
		HolidayEve:       isHolidayEve(d),
		Carnival:         toCarnival >= -4 && toCarnival <= 8,
		YearEnd:          d.Month() == time.December && d.Day() >= 15 || d.Month() == time.January && d.Day() <= 5,
		BrazilElection:   even,
		USElection:       even,
		WorldCup:         d.Year()%4 == 2,
		Olympics:         d.Year()%4 == 0,
	}
	for _, meeting := range copom {
		if !meeting.Before(d) {
			c.CopomKnown = d.Year() >= copom[0].Year()
			c.SessionsToCopom = SessionsBetween(d, meeting)
			break
		}
	}
	return c
}

func isHolidayEve(d time.Time) bool {
	if !IsSession(d) {
		return false
	}
	for next := d.AddDate(0, 0, 1); !IsSession(next); next = next.AddDate(0, 0, 1) {
		if next.Weekday() != time.Saturday && next.Weekday() != time.Sunday {
			return true
		}
	}
	return false
}
