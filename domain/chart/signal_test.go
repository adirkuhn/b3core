package chart

import (
	"testing"
	"time"
)

func TestASignalTellsWhatIsNewAfterAScan(t *testing.T) {
	session := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	before := session.AddDate(0, 0, -3)
	signal := func(date time.Time, confirmedOn *time.Time) Signal {
		status := SetupPending
		if confirmedOn != nil {
			status = SetupConfirmed
		}
		return Signal{Ticker: "PETR4", Setup: Setup{Name: RSIEarlyBreakout, Direction: Bullish, Date: date, Status: status,
			ConfirmedOn: confirmedOn}}
	}
	for name, tc := range map[string]struct {
		saved Saved
		want  SignalKind
		tells bool
	}{
		"new of the session":           {Saved{signal(session, nil), true}, SignalDetected, true},
		"new of an older session":      {Saved{signal(before, nil), true}, "", false},
		"confirmed in the session":     {Saved{signal(before, &session), false}, SignalConfirmed, true},
		"confirmed before the session": {Saved{signal(before, new(before.AddDate(0, 0, 1))), false}, "", false},
		"found confirmed":              {Saved{signal(before, &session), true}, SignalConfirmed, true},
	} {
		kind, tells := tc.saved.Tells(session)
		if kind != tc.want || tells != tc.tells {
			t.Errorf("%s: Tells() = %q, %v, want %q, %v", name, kind, tells, tc.want, tc.tells)
		}
	}
}

func TestSignalsOfTheLastSessions(t *testing.T) {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	bars := make([]Bar, 30)
	for i := range bars {
		bars[i] = Bar{Date: day.AddDate(0, 0, i)}
	}
	// The last session can still confirm a setup of ten sessions before.
	setups := []Setup{{Date: bars[5].Date}, {Date: bars[18].Date}, {Date: bars[19].Date}, {Date: bars[29].Date}}
	got := Recent("VALE3", bars, setups)
	if len(got) != 2 || !got[0].Setup.Date.Equal(bars[19].Date) || got[1].Ticker != "VALE3" {
		t.Errorf("Recent() = %+v", got)
	}
}

func TestASignalHasAURI(t *testing.T) {
	s := Signal{Ticker: "PETR4", Setup: Setup{Name: RSIEarlyBreakout, Direction: Bearish, Date: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)}}
	if got := s.URI(); got != "urn:b3lab:signal:PETR4:rsi_early_breakout:bearish:2026-12-23" {
		t.Errorf("URI() = %q", got)
	}
}
