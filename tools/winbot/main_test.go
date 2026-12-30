package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/config"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/recording"
)

var brt = time.FixedZone("BRT", -3*3600)

// session is a recorded rising market: bars of every frame up to 11:00 and
// an hour of ticks after it.
type session struct{ ticks []market.Tick }

func (s *session) History(_ context.Context, _ string, frame market.Timeframe, n int) ([]market.Bar, error) {
	end := time.Date(2026, 12, 29, 11, 0, 0, 0, brt)
	out := make([]market.Bar, n)
	price := market.Points(130000)
	for i := range n {
		move := market.Points(30)
		if i%5 >= 3 {
			move = -20
		}
		open := price
		price += move
		b := market.Bar{Start: end.Add(-time.Duration(n-i) * frame.Duration()), Frame: frame, Open: open, Close: price, Volume: 100}
		if price > open {
			b.High, b.Low = price+5, open
		} else {
			b.High, b.Low = open, price-5
		}
		out[i] = b
	}
	return out, nil
}

func (s *session) Ticks(context.Context, string) ([]market.Tick, error) {
	t := s.ticks
	s.ticks = nil
	return t, nil
}

func record(t *testing.T, dataDir string) {
	t.Helper()
	start := time.Date(2026, 12, 29, 11, 0, 0, 0, brt)
	s := &session{}
	bars, _ := s.History(context.Background(), "", market.M1, 300)
	price := bars[len(bars)-1].Close
	for i := range 3600 {
		if i%3 == 2 {
			price -= 5
		} else {
			price += 5
		}
		s.ticks = append(s.ticks, market.Tick{At: start.Add(time.Duration(i) * time.Second), Last: price, Bid: price - 5, Ask: price, Volume: int64(1 + i/30)})
	}
	rec, err := recording.NewRecorder(s, filepath.Join(dataDir, "recordings"), start)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []market.Timeframe{market.M1, market.M5, market.M15, market.M30, market.H1} {
		_, _ = rec.History(context.Background(), "WING27", f, 300)
	}
	_, _ = rec.Ticks(context.Background(), "WING27")
	_ = rec.Close()
}

func TestInitThenReplay(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "winbot.yaml")
	var out bytes.Buffer
	if err := run([]string{"init", "-config", path}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"init", "-config", path}, nil, &out); err == nil {
		t.Error("init overwrote the settings")
	}
	s, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	s.DataDir = filepath.Join(dir, "data")
	s.Advisor.Provider = "none"
	// The recording is a straight run, which the limits of a stretch skip.
	s.Signals.MaxVWAPATR, s.Signals.RSILimit = 0, 0
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	record(t, s.DataDir)

	out.Reset()
	if err := run([]string{"replay", "-config", path, "-day", "2026-12-29"}, nil, &out); err != nil {
		t.Fatalf("replay: %v", err)
	}
	got := out.String()
	var checks, entries int
	first := strings.SplitN(got, "\n", 2)[0]
	if _, err := fmt.Sscanf(first, "Replay of 2026-12-29 on WING27: %d checks, %d entries.", &checks, &entries); err != nil || entries == 0 {
		t.Fatalf("replay output:\n%s", got)
	}
	// Every entry closed, the last at the end of the replay.
	if closed := strings.Count(got, "→"); closed != entries {
		t.Errorf("%d trades closed of %d entries:\n%s", closed, entries, got)
	}
	if _, err := os.Stat(filepath.Join(s.DataDir, "recordings", "2026-12-29", "ticks.csv")); err != nil {
		t.Error(err)
	}
}

func TestUnknownCommand(t *testing.T) {
	if err := run([]string{"dance"}, nil, &bytes.Buffer{}); err == nil {
		t.Error("unknown command accepted")
	}
}

// The first start writes the settings, so that everything is set in the app.
func TestFirstStartWritesTheSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "winbot.yaml")
	err := run([]string{"-config", path, "-no-screen"}, strings.NewReader(""), &bytes.Buffer{})
	if err == nil {
		t.Fatal("started without an advisor key")
	}
	if _, statErr := config.Load(path); statErr != nil {
		t.Errorf("no settings written: %v", statErr)
	}
}

func TestTheReplayTellsWhyItDidNotEnter(t *testing.T) {
	ds := []application.Decision{
		{Outcome: application.OutcomeSkipped, Reason: "the signs do not all agree", Against: []string{"1m volume: none (volume 3, average 9)", "5m trend: none (x)"}},
		{Outcome: application.OutcomeSkipped, Reason: "the signs do not all agree", Against: []string{"1m volume: none (volume 2, average 9)"}},
		{Outcome: application.OutcomeSkipped, Reason: "stretched: RSI of 1m 75.0 past its limit"},
		{Outcome: application.OutcomeOpened},
	}
	got := whyNot(ds)
	for _, want := range []string{"the signs do not all agree 2", "stretched: RSI of 1m 1", "1m volume 2", "5m trend 1"} {
		if !strings.Contains(got, want) {
			t.Errorf("whyNot() = %q, lacks %q", got, want)
		}
	}
}
