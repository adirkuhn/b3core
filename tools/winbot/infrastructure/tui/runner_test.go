package tui_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/config"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/tui"
)

type runner struct {
	starts    int
	confirmed bool
	err       error
	ctl       *ctl
	stopped   int
}

func (r *runner) Start(_ config.Settings, liveConfirmed bool) (tui.Controller, error) {
	r.starts++
	r.confirmed = liveConfirmed
	if r.err != nil {
		return nil, r.err
	}
	return r.ctl, nil
}

func (r *runner) Stop() { r.stopped++ }

func idleModel(r *runner, s config.Settings) tui.Model {
	return tui.NewApp(nil, r, s, func(config.Settings) error { return nil }, &keys{})
}

func TestStartFromTheApp(t *testing.T) {
	r := &runner{ctl: &ctl{state: state()}}
	m := idleModel(r, config.Default())
	if v := m.View(); !strings.Contains(v, "not running") || !strings.Contains(v, "s start") {
		t.Errorf("idle view:\n%s", v)
	}
	after := press(m, "s")
	if r.starts != 1 || r.confirmed {
		t.Fatalf("starts %d confirmed %v", r.starts, r.confirmed)
	}
	if v := after.View(); !strings.Contains(v, "started") || !strings.Contains(v, "WING27") {
		t.Errorf("view:\n%s", v)
	}
}

func TestStartErrorStaysInTheApp(t *testing.T) {
	r := &runner{err: errors.New("MetaTrader 5 did not connect: open MetaTrader 5")}
	m := press(idleModel(r, config.Default()), "s")
	if v := m.View(); !strings.Contains(v, "did not start") || !strings.Contains(v, "open MetaTrader 5") {
		t.Errorf("view:\n%s", v)
	}
}

func TestLiveStartNeedsLIVETyped(t *testing.T) {
	s := config.Default()
	s.Mode = config.Live
	r := &runner{ctl: &ctl{state: state()}}
	m := press(idleModel(r, s), "s")
	if r.starts != 0 || !strings.Contains(m.View(), "type LIVE") {
		t.Fatalf("started without LIVE:\n%s", m.View())
	}
	press(m, "l", "i", "v", "e", "enter")
	if r.starts != 0 {
		t.Fatal("started on a lower-case live")
	}
	m = press(idleModel(r, s), "s", "L", "I", "V", "E", "enter")
	if r.starts != 1 || !r.confirmed {
		t.Errorf("starts %d confirmed %v", r.starts, r.confirmed)
	}
}

func TestRestartStopsTheRunningBot(t *testing.T) {
	c := &ctl{state: state()}
	r := &runner{ctl: c}
	m := press(tui.NewApp(c, r, config.Default(), nil, &keys{}), "s")
	if r.stopped != 1 || r.starts != 1 {
		t.Errorf("stopped %d starts %d", r.stopped, r.starts)
	}
	_ = m
}

func TestRestartRefusedWithAPosition(t *testing.T) {
	st := state()
	st.Position = &trade.Position{Plan: risk.Plan{Side: signal.Long}}
	c := &ctl{state: st}
	r := &runner{ctl: c}
	m := press(tui.NewApp(c, r, config.Default(), nil, &keys{}), "s")
	if r.starts != 0 || !strings.Contains(m.View(), "close the position") {
		t.Errorf("restarted with a position:\n%s", m.View())
	}
}

func TestTurnAFrameOff(t *testing.T) {
	var saved *config.Settings
	save := func(s config.Settings) error { saved = &s; return nil }
	m := moveTo(t, tui.New(&ctl{state: state()}, config.Default(), save, &keys{}), "signs of 30m")
	clear := []string{"enter"}
	for range 40 {
		clear = append(clear, "backspace")
	}
	m = press(m, append(append(clear, "o", "f", "f"), "enter")...)
	if saved == nil {
		t.Fatalf("not saved:\n%s", m.View())
	}
	if _, on := saved.Signals.Frames["30m"]; on {
		t.Errorf("30m still on: %v", saved.Signals.Frames)
	}
	if !strings.Contains(m.View(), "signs of 30m") || !strings.Contains(m.View(), "off") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestDecisionNamesWhatBlocked(t *testing.T) {
	st := state()
	st.Decisions[0].Against = []string{"30m structure: none (highs 1→2, lows 3→2)"}
	if v := tui.New(&ctl{state: st}, config.Default(), nil, &keys{}).View(); !strings.Contains(v, "30m structure") {
		t.Errorf("view:\n%s", v)
	}
}

func TestStatsShowTheAnalysis(t *testing.T) {
	st := state()
	st.Analysis = trade.Analysis{
		ByExit:       []trade.Group{{Key: "stop", Stats: trade.Stats{Trades: 3, Losses: 3, Net: -risk.Reais(120)}}},
		ByHour:       []trade.Group{{Key: "10h", Stats: trade.Stats{Trades: 3, WinRate: 33.3}}},
		ByConfidence: []trade.Group{{Key: "80-84%", Stats: trade.Stats{Trades: 2}}},
		LosersUpOneR: 2, LoserFavorableR: 0.8, WinnerAdverseR: 0.4, AverageMinutes: 9,
	}
	v := press(tui.New(&ctl{state: st}, config.Default(), nil, &keys{}), "2").View()
	for _, want := range []string{"By exit", "stop", "10h", "80-84%", "2 losers were 1R up", "0.8R", "0.4R", "e export"} {
		if !strings.Contains(v, want) {
			t.Errorf("stats view has no %q:\n%s", want, v)
		}
	}
}

func TestExportFromTheApp(t *testing.T) {
	called := 0
	m := tui.New(&ctl{state: state()}, config.Default(), nil, &keys{}).WithExport(func() (string, error) {
		called++
		return `data\export\trades-simulation.csv`, nil
	})
	m2 := press(m, "e")
	if called != 1 || !strings.Contains(m2.View(), `trades-simulation.csv`) {
		t.Errorf("called %d:\n%s", called, m2.View())
	}
	m3 := press(tui.New(&ctl{state: state()}, config.Default(), nil, &keys{}).WithExport(func() (string, error) {
		return "", errors.New("no trades yet")
	}), "e")
	if !strings.Contains(m3.View(), "no trades yet") {
		t.Errorf("view:\n%s", m3.View())
	}
}
