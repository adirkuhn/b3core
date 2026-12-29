package chart

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/domain/urn"
)

// Signal is a setup of a share found by the scan after a session.
type Signal struct {
	Ticker string
	Setup  Setup
}

// URI returns the canonical URI of the signal.
func (s Signal) URI() string {
	return urn.Prefix + "signal:" + s.Ticker + ":" + string(s.Setup.Name) + ":" + string(s.Setup.Direction) + ":" +
		s.Setup.Date.Format(time.DateOnly)
}

// SignalKind tells what happened to a signal.
type SignalKind string

// The kinds.
const (
	SignalDetected  SignalKind = "detected"
	SignalConfirmed SignalKind = "confirmed"
)

// Saved is a signal that a scan stored or changed. New means that it was not
// stored before.
type Saved struct {
	Signal
	New bool
}

// Tells returns what a scan of the session has to say about a saved signal:
// a setup of the session itself, or a confirmation in it. Older setups that a
// scan finds for the first time are old news.
func (s Saved) Tells(session time.Time) (SignalKind, bool) {
	if s.Setup.Status == SetupConfirmed && s.Setup.ConfirmedOn != nil && s.Setup.ConfirmedOn.Equal(session) {
		return SignalConfirmed, true
	}
	if s.New && s.Setup.Date.Equal(session) {
		return SignalDetected, true
	}
	return "", false
}

// Recent returns the setups that the last session of the bars can still
// confirm, as signals of the ticker.
func Recent(ticker string, bars []Bar, setups []Setup) []Signal {
	if len(bars) == 0 {
		return nil
	}
	first := bars[max(0, len(bars)-1-setupConfirmBars)].Date
	var out []Signal
	for _, s := range setups {
		if !s.Date.Before(first) {
			out = append(out, Signal{ticker, s})
		}
	}
	return out
}

// SignalFilter narrows a list of signals. Empty fields match everything.
type SignalFilter struct {
	Since     time.Time
	Direction Direction
	Status    SetupStatus
	Setup     SetupName
	// Tickers is nil for every share.
	Tickers []string
	// Top keeps only the stocks of that many with the highest traded value;
	// zero keeps every one.
	Top int
	// First are stocks kept whatever Top says and listed before the rest,
	// such as those a user watches.
	First  []string
	Limit  int
	Offset int
}

// ListedSignal is a signal with what a list shows of its share.
type ListedSignal struct {
	Signal
	Name      string
	Close     float64
	Liquidity float64
	// Watched is true for a stock of First.
	Watched bool
}

// Signals stores the signals of the scans.
type Signals interface {
	// Save inserts new signals and updates the status of known ones. It
	// returns those that were inserted or changed.
	Save(ctx context.Context, signals []Signal) ([]Saved, error)
	// List returns a page of signals, newest first, and how many match.
	List(ctx context.Context, f SignalFilter) ([]ListedSignal, int, error)
}
