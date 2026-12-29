// Package session knows when the mini index trades and when the bot may open
// or must close a position.
package session

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Schedule is the trading day of the mini index, on the clock of Brasília.
type Schedule struct {
	loc                       *time.Location
	open, close               time.Duration // since midnight
	noEntryFirst, noEntryLast time.Duration
	flattenBefore             time.Duration
	blackouts                 [][2]time.Duration
	holidays                  map[string]bool
}

// New reads the hours as HH:MM, the blackouts as HH:MM-HH:MM, such as the
// minutes around news, and the holidays as YYYY-MM-DD.
func New(loc *time.Location, open, close string, noEntryFirst, noEntryLast, flattenBefore time.Duration, blackouts, holidays []string) (Schedule, error) {
	s := Schedule{loc: loc, noEntryFirst: noEntryFirst, noEntryLast: noEntryLast, flattenBefore: flattenBefore, holidays: map[string]bool{}}
	var err error
	if s.open, err = clock(open); err != nil {
		return Schedule{}, err
	}
	if s.close, err = clock(close); err != nil {
		return Schedule{}, err
	}
	if s.close <= s.open {
		return Schedule{}, errors.New("the session must close after it opens")
	}
	for _, b := range blackouts {
		from, to, ok := strings.Cut(b, "-")
		if !ok {
			return Schedule{}, fmt.Errorf("blackout %q: use HH:MM-HH:MM", b)
		}
		f, err := clock(from)
		if err != nil {
			return Schedule{}, err
		}
		t, err := clock(to)
		if err != nil || t <= f {
			return Schedule{}, fmt.Errorf("blackout %q: must end after it starts", b)
		}
		s.blackouts = append(s.blackouts, [2]time.Duration{f, t})
	}
	for _, h := range holidays {
		if _, err := time.Parse(time.DateOnly, h); err != nil {
			return Schedule{}, fmt.Errorf("holiday %q: use YYYY-MM-DD", h)
		}
		s.holidays[h] = true
	}
	return s, nil
}

func clock(s string) (time.Duration, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("time %q: use HH:MM", s)
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, nil
}

func (s Schedule) local(t time.Time) (time.Time, time.Duration) {
	t = t.In(s.loc)
	midnight := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, s.loc)
	return midnight, t.Sub(midnight)
}

// TradingDay tells whether the market opens on the day of t.
func (s Schedule) TradingDay(t time.Time) bool {
	t = t.In(s.loc)
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return false
	}
	return !s.holidays[t.Format(time.DateOnly)]
}

// Start is the opening of the session of the day of t.
func (s Schedule) Start(t time.Time) time.Time {
	midnight, _ := s.local(t)
	return midnight.Add(s.open)
}

// CanEnter tells whether a new position may open at t, and why not.
func (s Schedule) CanEnter(t time.Time) (bool, string) {
	if !s.TradingDay(t) {
		return false, "no session today"
	}
	_, now := s.local(t)
	switch {
	case now < s.open || now >= s.close:
		return false, "market closed"
	case now < s.open+s.noEntryFirst:
		return false, "first minutes of the session"
	case now >= s.close-s.noEntryLast:
		return false, "last minutes of the session"
	}
	for _, b := range s.blackouts {
		if now >= b[0] && now < b[1] {
			return false, "blackout for news"
		}
	}
	return true, ""
}

// MustFlatten tells whether every position must be closed at t.
func (s Schedule) MustFlatten(t time.Time) bool {
	if !s.TradingDay(t) {
		return true
	}
	_, now := s.local(t)
	return now < s.open || now >= s.close-s.flattenBefore
}

// Day names the trading day of t, as YYYY-MM-DD on the clock of Brasília.
func (s Schedule) Day(t time.Time) string { return t.In(s.loc).Format(time.DateOnly) }

// Location is the time zone of the session.
func (s Schedule) Location() *time.Location { return s.loc }
