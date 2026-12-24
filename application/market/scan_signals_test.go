package market_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// scanned implements the ports of the scan in memory.
type scanned struct {
	world
	bars     map[string][]market.AssetBar
	liquid   []string
	minimum  float64
	sessions int
	known    map[string]chart.Signal
	saved    []chart.Signal
	payloads []events.SignalPayload
}

func (s *scanned) Liquid(_ context.Context, date time.Time, sessions int, minimum float64) ([]string, error) {
	if !s.inTx {
		return nil, errors.New("outside a transaction")
	}
	s.minimum, s.sessions = minimum, sessions
	return s.liquid, nil
}

func (s *scanned) Bars(_ context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error) {
	if limit != app.AnalysedBars {
		return nil, errors.New("the scan reads the bars of the analysis")
	}
	return s.bars[ticker], nil
}

func (s *scanned) Save(_ context.Context, signals []chart.Signal) ([]chart.Saved, error) {
	s.saved = append(s.saved, signals...)
	var out []chart.Saved
	for _, sig := range signals {
		before, ok := s.known[sig.URI()]
		if !ok || before.Setup.Status != sig.Setup.Status {
			out = append(out, chart.Saved{Signal: sig, New: !ok})
		}
	}
	return out, nil
}

func (s *scanned) List(context.Context, chart.SignalFilter) ([]chart.ListedSignal, int, error) {
	return nil, 0, nil
}

func (s *scanned) Record(_ context.Context, e events.Event) error {
	s.events = append(s.events, e.Type)
	s.payloads = append(s.payloads, e.Payload.(events.SignalPayload))
	return nil
}

func sessionsUntil(ticker string, last time.Time, n int) []market.AssetBar {
	bars := make([]market.AssetBar, n)
	for i := range bars {
		date := last.AddDate(0, 0, i-n+1)
		bars[i] = market.AssetBar{Ticker: ticker, Bar: chart.Bar{Date: date, Open: 10, High: 11, Low: 9, Close: 10}}
	}
	return bars
}

func TestScanSignalsStoresRecentBreakoutsAndTellsWhatIsNew(t *testing.T) {
	session := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	level := 12.0
	pending := chart.Setup{Name: chart.RSIEarlyBreakout, Direction: chart.Bullish, Date: session.AddDate(0, 0, -4), Level: &level,
		Status: chart.SetupPending}
	confirmed := pending
	confirmed.Status, confirmed.ConfirmedOn = chart.SetupConfirmed, &session
	fresh := chart.Setup{Name: chart.RSIEarlyBreakout, Direction: chart.Bearish, Date: session, Level: &level, Status: chart.SetupPending}
	old := chart.Setup{Name: chart.RSIEarlyBreakout, Direction: chart.Bearish, Date: session.AddDate(0, 0, -40), Level: &level}
	w := &scanned{
		liquid: []string{"PETR4", "VALE3", "STALE3"},
		bars: map[string][]market.AssetBar{
			"PETR4":  sessionsUntil("PETR4", session, 100),
			"VALE3":  sessionsUntil("VALE3", session, 100),
			"STALE3": sessionsUntil("STALE3", session.AddDate(0, 0, -1), 100),
		},
		known: map[string]chart.Signal{},
	}
	w.known[chart.Signal{Ticker: "PETR4", Setup: pending}.URI()] = chart.Signal{Ticker: "PETR4", Setup: pending}
	detect := func(bars []chart.Bar) []chart.Setup {
		switch bars[len(bars)-1].Date {
		case session:
			if bars[0].Close != 10 {
				return nil
			}
			return []chart.Setup{old, confirmed, fresh}
		}
		return []chart.Setup{fresh}
	}
	uc := app.NewScanSignals(w, w, w, stored{values: map[string]string{settings.SignalsMinLiquidity: "1000000"}}, w, w, detect)
	n, err := uc.Execute(t.Context(), app.ImportInput{Date: session, Origin: origin})
	if err != nil {
		t.Fatal(err)
	}
	// PETR4 and VALE3 each keep the confirmed and the fresh setup; STALE3 has
	// no bar of the session.
	if n != 4 || len(w.saved) != 4 || w.minimum != 1e6 || w.sessions != 21 {
		t.Fatalf("n = %d, saved = %+v, minimum %v, sessions %d", n, w.saved, w.minimum, w.sessions)
	}
	for _, s := range w.saved {
		if s.Ticker == "STALE3" || s.Setup.Date.Equal(old.Date) {
			t.Errorf("saved %+v", s)
		}
	}
	// PETR4 was pending and is confirmed now; VALE3 is new and confirmed, which
	// tells the confirmation; both fresh setups are detected.
	want := []string{"chart.signal.confirmed", "chart.signal.detected", "chart.signal.confirmed", "chart.signal.detected"}
	if !slices.Equal(w.events, want) {
		t.Fatalf("events = %v", w.events)
	}
	if p := w.payloads[0]; p.Ticker != "PETR4" || p.Setup != "rsi_early_breakout" || p.Direction != "bullish" || p.Date != "2026-12-19" ||
		p.Level == nil || *p.Level != 12 || p.ConfirmedOn != "2026-12-23" {
		t.Errorf("payload = %+v", p)
	}
}

// Before the prices of the session are stored, no share is liquid on it: the
// run fails, so that it is tried again later.
func TestScanSignalsWaitsForThePricesOfTheSession(t *testing.T) {
	w := &scanned{}
	uc := app.NewScanSignals(w, w, w, stored{}, w, w, func([]chart.Bar) []chart.Setup { return nil })
	if n, err := uc.Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin}); !errors.Is(err, market.ErrNotPublished) || n != 0 || len(w.events) != 0 {
		t.Errorf("n = %d, err = %v, events = %v", n, err, w.events)
	}
}

func TestScanSignalsWithoutSetupsStoresNothing(t *testing.T) {
	w := &scanned{liquid: []string{"PETR4"}, bars: map[string][]market.AssetBar{"PETR4": sessionsUntil("PETR4", friday, 50)}}
	uc := app.NewScanSignals(w, w, w, stored{}, w, w, func([]chart.Bar) []chart.Setup { return nil })
	if n, err := uc.Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin}); err != nil || n != 0 || len(w.saved) != 0 {
		t.Errorf("n = %d, err = %v, saved = %v", n, err, w.saved)
	}
}
