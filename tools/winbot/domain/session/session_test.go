package session_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/session"
)

var brt = time.FixedZone("BRT", -3*3600)

func at(day int, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, brt)
}

func schedule(t *testing.T) session.Schedule {
	t.Helper()
	s, err := session.New(brt, "09:00", "18:25", 15*time.Minute, 30*time.Minute, 10*time.Minute,
		[]string{"10:25-10:35"}, []string{"2026-12-31"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return s
}

func TestCanEnter(t *testing.T) {
	s := schedule(t)
	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"before the open", at(29, 8, 59), false},
		{"first minutes", at(29, 9, 10), false},
		{"after the first minutes", at(29, 9, 15), true},
		{"blackout", at(29, 10, 30), false},
		{"after the blackout", at(29, 10, 35), true},
		{"last half hour", at(29, 17, 55), false},
		{"just before it", at(29, 17, 54), true},
		{"saturday", at(26, 11, 0), false},
		{"holiday", at(31, 11, 0), false},
	}
	for _, tt := range tests {
		ok, reason := s.CanEnter(tt.at)
		if ok != tt.want {
			t.Errorf("%s: CanEnter() = %v (%s), want %v", tt.name, ok, reason, tt.want)
		}
		if !ok && reason == "" {
			t.Errorf("%s: no reason given", tt.name)
		}
	}
}

func TestMustFlatten(t *testing.T) {
	s := schedule(t)
	if s.MustFlatten(at(29, 18, 14)) {
		t.Error("flatten at 18:14")
	}
	if !s.MustFlatten(at(29, 18, 15)) {
		t.Error("no flatten at 18:15")
	}
	if !s.MustFlatten(at(26, 11, 0)) {
		t.Error("no flatten outside a session day")
	}
}

func TestSessionStart(t *testing.T) {
	s := schedule(t)
	got := s.Start(at(29, 14, 3))
	if !got.Equal(at(29, 9, 0)) {
		t.Errorf("Start() = %s, want 09:00 of the day", got)
	}
}

func TestNewRefusesBadTimes(t *testing.T) {
	bad := [][2]string{{"25:00", "18:00"}, {"18:00", "09:00"}, {"9h", "18:00"}}
	for _, b := range bad {
		if _, err := session.New(brt, b[0], b[1], 0, 0, 0, nil, nil); err == nil {
			t.Errorf("New(%s, %s) error = nil", b[0], b[1])
		}
	}
	if _, err := session.New(brt, "09:00", "18:00", 0, 0, 0, []string{"11:00"}, nil); err == nil {
		t.Error("bad blackout accepted")
	}
	if _, err := session.New(brt, "09:00", "18:00", 0, 0, 0, nil, []string{"31/12"}); err == nil {
		t.Error("bad holiday accepted")
	}
}

func TestDayKey(t *testing.T) {
	s := schedule(t)
	// 01:30 UTC of the 30th is still the 29th in Brasília.
	if got := s.Day(time.Date(2026, 12, 30, 1, 30, 0, 0, time.UTC)); got != "2026-12-29" {
		t.Errorf("Day() = %s, want 2026-12-29", got)
	}
}
