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
		case "left":
			msg = tea.KeyMsg{Type: tea.KeyLeft}
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		case "space":
			msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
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
	m := tui.New(&ctl{state: state()}, config.Default(), nil, &keys{})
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
	if view := tui.New(&ctl{state: s}, config.Default(), nil, &keys{}).View(); !strings.Contains(view, "LIVE: REAL ORDERS") {
		t.Errorf("no live banner:\n%s", view)
	}
}

func TestStatsView(t *testing.T) {
	view := press(tui.New(&ctl{state: state()}, config.Default(), nil, &keys{}), "2").View()
	for _, want := range []string{"win rate 100.0%", "R$ 119,00", "target", "max drawdown"} {
		if !strings.Contains(view, want) {
			t.Errorf("stats has no %q:\n%s", want, view)
		}
	}
}

func TestKillSwitchAsksFirst(t *testing.T) {
	c := &ctl{state: state()}
	m := press(tui.New(c, config.Default(), nil, &keys{}), "k", "n")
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
	m := press(moveTo(t, tui.New(c, config.Default(), save, &keys{}), "risk per trade"), "enter", "backspace", "backspace", "backspace", "8", "0", "enter")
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
	m := press(moveTo(t, tui.New(&ctl{state: state()}, config.Default(), save, &keys{}), "max daily loss"), "enter", "backspace", "backspace", "backspace", "1", "0", "enter")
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
	m := press(moveTo(t, tui.New(&ctl{state: s}, config.Default(), nil, &keys{}), "risk per trade"), "enter")
	if !strings.Contains(m.View(), "close the position before changing the risk") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestAppliedLaterWhenTheEngineRefuses(t *testing.T) {
	c := &ctl{state: state(), limitsErr: errors.New("busy")}
	save := func(config.Settings) error { return nil }
	m := press(moveTo(t, tui.New(c, config.Default(), save, &keys{}), "risk per trade"), "enter", "backspace", "9", "enter")
	if !strings.Contains(m.View(), "saved, not applied") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestTextFromOutsideCannotDriveTheTerminal(t *testing.T) {
	s := state()
	s.Status = "broker: refused \x1b]0;pwned\x07"
	s.Decisions = []application.Decision{{Outcome: application.OutcomeError, Reason: "order failed: \x1b[2J", AdviceErr: "x\x1b[31m"}}
	view := tui.New(&ctl{state: s}, config.Default(), nil, &keys{}).View()
	if strings.Contains(view, "\x1b]0;") || strings.Contains(view, "\x1b[2J") || strings.Contains(view, "\x07") {
		t.Errorf("control codes reached the screen: %q", view)
	}
}

type keys struct {
	saved map[string]string
	err   error
}

func (k *keys) Has(provider string) bool { _, ok := k.saved[provider]; return ok }
func (k *keys) Store(provider, key string) error {
	if k.err != nil {
		return k.err
	}
	if k.saved == nil {
		k.saved = map[string]string{}
	}
	k.saved[provider] = key
	return nil
}

// moveTo selects the settings field whose label starts with prefix.
func moveTo(t *testing.T, m tea.Model, prefix string) tea.Model {
	t.Helper()
	m = press(m, "3")
	for range 150 {
		if strings.Contains(m.View(), "▶ "+prefix) {
			return m
		}
		m = press(m, "down")
	}
	t.Fatalf("no field %q:\n%s", prefix, m.View())
	return m
}

func TestChoicesCycleOnEnter(t *testing.T) {
	var saved *config.Settings
	save := func(s config.Settings) error { saved = &s; return nil }
	m := moveTo(t, tui.New(&ctl{state: state()}, config.Default(), save, &keys{}), "effort")
	press(m, "enter")
	if saved == nil || saved.Advisor.Effort != "high" {
		t.Fatalf("saved = %+v", saved)
	}
}

func TestEditSessionList(t *testing.T) {
	var saved *config.Settings
	save := func(s config.Settings) error { saved = &s; return nil }
	m := moveTo(t, tui.New(&ctl{state: state()}, config.Default(), save, &keys{}), "blackouts")
	press(m, append([]string{"enter"}, append(strings.Split("10:00-10:05, 14:30-14:35", ""), "enter")...)...)
	if saved == nil || len(saved.Session.Blackouts) != 2 || saved.Session.Blackouts[1] != "14:30-14:35" {
		t.Fatalf("saved = %+v", saved)
	}
}

func TestMarkTheSignsOfAFrame(t *testing.T) {
	var saved *config.Settings
	save := func(s config.Settings) error { saved = &s; return nil }
	start := config.Default()
	m := moveTo(t, tui.New(&ctl{state: state()}, start, save, &keys{}), "signs of 1m")
	if v := m.View(); !strings.Contains(v, "[on]") || !strings.Contains(v, "[x] vwap") || !strings.Contains(v, "[x] volume") {
		t.Fatalf("view:\n%s", v)
	}
	// on, trend, momentum, vwap: three to the right.
	m = press(m, "right", "right", "right", "space")
	if saved == nil || strings.Join(saved.Signals.Frames["1m"], ",") != "trend,momentum,volume" {
		t.Fatalf("saved = %+v", saved)
	}
	if !strings.Contains(m.View(), "[ ] vwap") {
		t.Errorf("view:\n%s", m.View())
	}
	m = press(m, "enter")
	if strings.Join(saved.Signals.Frames["1m"], ",") != "trend,momentum,vwap,volume" {
		t.Errorf("marked again = %v", saved.Signals.Frames["1m"])
	}
	if len(start.Signals.Frames["1m"]) != 4 {
		t.Error("the edit changed the settings it started from")
	}
}

func TestTheLastSignOfAFrameIsNotTakenOff(t *testing.T) {
	start := config.Default()
	start.Signals.Frames["5m"] = []string{"trend"}
	var saved *config.Settings
	save := func(s config.Settings) error { saved = &s; return nil }
	m := moveTo(t, tui.New(&ctl{state: state()}, start, save, &keys{}), "signs of 5m")
	m = press(m, "right", "space")
	if saved != nil || !strings.Contains(m.View(), "turn the frame off instead") {
		t.Errorf("saved = %+v\n%s", saved, m.View())
	}
}

func TestAFrameTurnedOnAgainKeepsItsSigns(t *testing.T) {
	start := config.Default()
	start.Signals.Frames["15m"] = []string{"trend", "vwap"}
	var saved *config.Settings
	save := func(s config.Settings) error { saved = &s; return nil }
	m := moveTo(t, tui.New(&ctl{state: state()}, start, save, &keys{}), "signs of 15m")
	m = press(m, "space")
	if _, on := saved.Signals.Frames["15m"]; on || !strings.Contains(m.View(), "[off]") {
		t.Fatalf("still on: %v\n%s", saved.Signals.Frames, m.View())
	}
	press(m, "space")
	if strings.Join(saved.Signals.Frames["15m"], ",") != "trend,vwap" {
		t.Errorf("on again = %v", saved.Signals.Frames["15m"])
	}
}

func TestASignMarkedInAFrameOffTurnsItOn(t *testing.T) {
	start := config.Default()
	delete(start.Signals.Frames, "30s")
	var saved *config.Settings
	save := func(s config.Settings) error { saved = &s; return nil }
	m := moveTo(t, tui.New(&ctl{state: state()}, start, save, &keys{}), "signs of 30s")
	press(m, "right", "right", "right", "right", "right", "space")
	if saved == nil || strings.Join(saved.Signals.Frames["30s"], ",") != "volume" {
		t.Errorf("saved = %+v", saved)
	}
}

func TestAPIKeyIsHiddenAndStored(t *testing.T) {
	k := &keys{}
	var saved bool
	save := func(config.Settings) error { saved = true; return nil }
	m := moveTo(t, tui.New(&ctl{state: state()}, config.Default(), save, k), "Claude API key")
	if !strings.Contains(m.View(), "not saved") {
		t.Errorf("view:\n%s", m.View())
	}
	m = press(m, append([]string{"enter"}, strings.Split("sk-ant-secret", "")...)...)
	if strings.Contains(m.View(), "secret") {
		t.Fatalf("the key is shown:\n%s", m.View())
	}
	m = press(m, "enter")
	if k.saved["claude"] != "sk-ant-secret" || saved {
		t.Fatalf("keys = %v, file saved %v", k.saved, saved)
	}
	if v := m.View(); strings.Contains(v, "secret") || !strings.Contains(v, "saved in the Credential Manager") {
		t.Errorf("view:\n%s", v)
	}
}

func TestBadAPIKeyIsRefused(t *testing.T) {
	k := &keys{err: errors.New("an Anthropic API key starts with sk-ant-")}
	m := moveTo(t, tui.New(&ctl{state: state()}, config.Default(), nil, k), "Claude API key")
	m = press(m, "enter", "x", "enter")
	if !strings.Contains(m.View(), "sk-ant-") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestSettingsScroll(t *testing.T) {
	m, _ := tui.New(&ctl{state: state()}, config.Default(), nil, &keys{}).Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m = moveTo(t, m, "slippage")
	if v := m.View(); strings.Contains(v, "risk per trade") || strings.Count(v, "\n") > 22 {
		t.Errorf("the list does not scroll:\n%s", v)
	}
}

func TestTheStrategyIsChosenAmongThoseSaved(t *testing.T) {
	var saved *config.Settings
	save := func(s config.Settings) error { saved = &s; return nil }
	s := config.Default()
	s.Strategies = map[string]string{"b-5m": "frames.1m=off", "a-hours": "reward_risk=1,5"}
	m := moveTo(t, tui.New(&ctl{state: state()}, s, save, &keys{}), "strategy")
	if view := m.View(); !strings.Contains(view, "none / a-hours / b-5m") {
		t.Errorf("the choices are not shown:\n%s", view)
	}
	m = press(m, "enter")
	if saved == nil || saved.Strategy != "a-hours" {
		t.Fatalf("saved = %+v", saved)
	}
	if view := m.View(); !strings.Contains(view, "reward_risk=1,5") {
		t.Errorf("the changes of the strategy are not shown:\n%s", view)
	}
	press(m, "enter", "enter")
	if saved.Strategy != "" {
		t.Errorf("after the last the strategy is %q, want none", saved.Strategy)
	}
}
