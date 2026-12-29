package tui_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/config"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/tui"
)

type ctl struct {
	state            application.State
	halted, flattens int
	limits           *risk.Limits
	limitsErr        error
}

func (c *ctl) State() application.State { return c.state }
func (c *ctl) Halt(string)              { c.halted++ }
func (c *ctl) Resume()                  {}
func (c *ctl) Flatten()                 { c.flattens++ }
func (c *ctl) SetLimits(l risk.Limits) error {
	if c.limitsErr != nil {
		return c.limitsErr
	}
	c.limits = &l
	return nil
}

func state() application.State {
	at := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	limits, _ := config.Default().Limits()
	tr := trade.Trade{Position: trade.Position{Plan: risk.Plan{Side: signal.Long, Entry: 130000, Contracts: 2}, OpenedAt: at},
		ClosedAt: at.Add(time.Minute), Exit: 130300, ExitReason: trade.ExitTarget, Net: risk.Reais(119)}
	return application.State{
		Mode: "simulation", Symbol: "WING27", Advisor: "claude-opus-5-6", Now: at, Limits: limits,
		Day:         risk.Day{Realized: risk.Reais(119), Trades: 1},
		TodayTrades: []trade.Trade{tr}, Today: trade.Summarize([]trade.Trade{tr}), All: trade.Summarize([]trade.Trade{tr}),
		Decisions: []application.Decision{{At: at, Outcome: application.OutcomeSkipped, Reason: "the signs do not all agree"}},
	}
}

func press(m tea.Model, keys ...string) tea.Model {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "backspace":
			msg = tea.KeyMsg{Type: tea.KeyBackspace}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		m, _ = m.Update(msg)
	}
	return m
}

func TestTradingView(t *testing.T) {
	m := tui.New(&ctl{state: state()}, config.Default(), nil)
	view := m.View()
	for _, want := range []string{"SIMULATION", "WING27", "11:00:00", "claude-opus-5-6", "flat", "the signs do not all agree", "daily loss used"} {
		if !strings.Contains(view, want) {
			t.Errorf("view has no %q:\n%s", want, view)
		}
	}
}

func TestLiveIsShown(t *testing.T) {
	s := state()
	s.Mode = "live"
	if view := tui.New(&ctl{state: s}, config.Default(), nil).View(); !strings.Contains(view, "LIVE: REAL ORDERS") {
		t.Errorf("no live banner:\n%s", view)
	}
}

func TestStatsView(t *testing.T) {
	view := press(tui.New(&ctl{state: state()}, config.Default(), nil), "2").View()
	for _, want := range []string{"win rate 100.0%", "R$ 119,00", "target", "max drawdown"} {
		if !strings.Contains(view, want) {
			t.Errorf("stats has no %q:\n%s", want, view)
		}
	}
}

func TestKillSwitchAsksFirst(t *testing.T) {
	c := &ctl{state: state()}
	m := press(tui.New(c, config.Default(), nil), "k", "n")
	if c.halted != 0 {
		t.Fatal("halted without a yes")
	}
	press(m, "k", "y")
	if c.halted != 1 {
		t.Error("not halted after a yes")
	}
}

func TestEditRiskSavesAndApplies(t *testing.T) {
	c := &ctl{state: state()}
	var saved *config.Settings
	save := func(s config.Settings) error { saved = &s; return nil }
	m := press(tui.New(c, config.Default(), save), "3", "enter", "backspace", "backspace", "backspace", "8", "0", "enter")
	if saved == nil || saved.Risk.RiskPerTrade != "80" {
		t.Fatalf("saved = %+v", saved)
	}
	if c.limits == nil || c.limits.RiskPerTrade != risk.Reais(80) {
		t.Errorf("limits = %+v", c.limits)
	}
	if !strings.Contains(m.View(), "saved and applied") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestEditRefusesBadValues(t *testing.T) {
	var saved bool
	save := func(config.Settings) error { saved = true; return nil }
	m := press(tui.New(&ctl{state: state()}, config.Default(), save), "3", "down", "enter", "backspace", "backspace", "backspace", "1", "0", "enter")
	if saved {
		t.Fatal("saved a daily loss under the risk per trade")
	}
	if !strings.Contains(m.View(), "not saved") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestRiskIsLockedWithAPosition(t *testing.T) {
	s := state()
	s.Position = &trade.Position{Plan: risk.Plan{Side: signal.Long}}
	m := press(tui.New(&ctl{state: s}, config.Default(), nil), "3", "enter")
	if !strings.Contains(m.View(), "close the position before changing the risk") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestAppliedLaterWhenTheEngineRefuses(t *testing.T) {
	c := &ctl{state: state(), limitsErr: errors.New("busy")}
	save := func(config.Settings) error { return nil }
	m := press(tui.New(c, config.Default(), save), "3", "enter", "backspace", "9", "enter")
	if !strings.Contains(m.View(), "saved, not applied") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestTextFromOutsideCannotDriveTheTerminal(t *testing.T) {
	s := state()
	s.Status = "broker: refused \x1b]0;pwned\x07"
	s.Decisions = []application.Decision{{Outcome: application.OutcomeError, Reason: "order failed: \x1b[2J", AdviceErr: "x\x1b[31m"}}
	view := tui.New(&ctl{state: s}, config.Default(), nil).View()
	if strings.Contains(view, "\x1b]0;") || strings.Contains(view, "\x1b[2J") || strings.Contains(view, "\x07") {
		t.Errorf("control codes reached the screen: %q", view)
	}
}
