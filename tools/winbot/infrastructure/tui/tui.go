// Package tui is the terminal screen of the bot: the trading of the day, the
// stats of every trade and the settings.
package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/config"
)

// Controller is the engine as the screen drives it.
type Controller interface {
	State() application.State
	Halt(reason string)
	Resume()
	Flatten()
	SetLimits(risk.Limits) error
}

// SaveFunc writes new settings to winbot.yaml.
type SaveFunc func(config.Settings) error

type tab int

const (
	tabTrading tab = iota
	tabStats
	tabSettings
)

// confirm is an action waiting for y.
type confirm int

const (
	confirmNone confirm = iota
	confirmHalt
	confirmFlatten
	confirmQuit
)

type tickMsg time.Time

// Model is the screen.
type Model struct {
	ctl      Controller
	settings config.Settings
	save     SaveFunc
	state    application.State
	tab      tab
	confirm  confirm
	message  string
	width    int

	field   int
	editing bool
	input   string
}

// New builds the screen.
func New(ctl Controller, settings config.Settings, save SaveFunc) Model {
	return Model{ctl: ctl, settings: settings, save: save, state: ctl.State(), width: 100}
}

// Init starts the refresh.
func (m Model) Init() tea.Cmd { return refresh() }

func refresh() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Update handles keys and refreshes.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		m.state = m.ctl.State()
		return m, refresh()
	case tea.WindowSizeMsg:
		m.width = msg.Width
		return m, nil
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m Model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.editing {
		return m.editKey(k)
	}
	key := k.String()
	if m.confirm != confirmNone {
		action := m.confirm
		m.confirm = confirmNone
		if key != "y" {
			m.message = "cancelled"
			return m, nil
		}
		switch action {
		case confirmHalt:
			m.ctl.Halt("kill switch")
			m.message = "halted: the position is being closed and no trade will open"
		case confirmFlatten:
			m.ctl.Flatten()
			m.message = "closing the position"
		case confirmQuit:
			return m, tea.Quit
		}
		return m, nil
	}
	switch key {
	case "1":
		m.tab = tabTrading
	case "2":
		m.tab = tabStats
	case "3":
		m.tab = tabSettings
	case "tab":
		m.tab = (m.tab + 1) % 3
	case "k", "K":
		m.confirm = confirmHalt
		m.message = "KILL SWITCH: close the position and stop trading for the day? y/n"
	case "f":
		if m.state.Position == nil {
			m.message = "no position to close"
		} else {
			m.confirm = confirmFlatten
			m.message = "close the position at market? y/n"
		}
	case "r":
		m.ctl.Resume()
		m.message = "resume asked: a halt by the daily loss stays for the day"
	case "q", "ctrl+c":
		m.confirm = confirmQuit
		m.message = "quit? " + quitWarning(m.state) + " y/n"
	case "up":
		if m.tab == tabSettings && m.field > 0 {
			m.field--
		}
	case "down":
		if m.tab == tabSettings && m.field < len(fields)-1 {
			m.field++
		}
	case "enter":
		if m.tab == tabSettings {
			f := fields[m.field]
			if f.risk && m.state.Position != nil {
				m.message = "close the position before changing the risk"
				return m, nil
			}
			m.editing, m.input = true, f.get(m.settings)
		}
	}
	return m, nil
}

func quitWarning(s application.State) string {
	switch {
	case s.Position == nil:
		return ""
	case s.Position.Live:
		return "The position stays open in MetaTrader 5 with its stop and target."
	default:
		return "The simulated position is dropped."
	}
}

func (m Model) editKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.Type {
	case tea.KeyEsc:
		m.editing, m.message = false, "not changed"
	case tea.KeyEnter:
		m.editing = false
		m.message = m.commit(fields[m.field], m.input)
	case tea.KeyBackspace:
		if r := []rune(m.input); len(r) > 0 {
			m.input = string(r[:len(r)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		if len(m.input) < 40 {
			m.input += string(k.Runes)
		}
	}
	return m, nil
}

// commit applies an edit: the file first, then the limits of the engine.
func (m *Model) commit(f field, value string) string {
	next := m.settings
	if err := f.set(&next, strings.TrimSpace(value)); err != nil {
		return "not saved: " + err.Error()
	}
	if err := next.Validate(); err != nil {
		return "not saved: " + err.Error()
	}
	if err := m.save(next); err != nil {
		return "not saved: " + err.Error()
	}
	m.settings = next
	if !f.risk {
		return "saved: applies on the next start"
	}
	limits, _ := next.Limits()
	if err := m.ctl.SetLimits(limits); err != nil {
		return "saved, not applied: " + err.Error()
	}
	return "saved and applied"
}

var (
	title  = lipgloss.NewStyle().Bold(true)
	faint  = lipgloss.NewStyle().Faint(true)
	good   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	bad    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	warn   = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true)
	banner = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("1")).Padding(0, 1)
	chosen = lipgloss.NewStyle().Reverse(true)
)

func money(m risk.Money) string {
	if m < 0 {
		return bad.Render(m.String())
	}
	if m > 0 {
		return good.Render(m.String())
	}
	return m.String()
}

// View draws the screen.
func (m Model) View() string {
	var b strings.Builder
	s := m.state
	mode := strings.ToUpper(s.Mode)
	if s.Mode == config.Live {
		mode = banner.Render("LIVE: REAL ORDERS")
	}
	fmt.Fprintf(&b, "%s  %s  %s  %s  advisor %s\n", title.Render("winbot"), mode, s.Symbol, s.Now.In(config.Brasilia).Format("15:04:05"), orNone(s.Advisor))
	tabs := []string{"1 Trading", "2 Stats", "3 Settings"}
	for i, t := range tabs {
		if tab(i) == m.tab {
			t = chosen.Render(" " + t + " ")
		} else {
			t = " " + t + " "
		}
		b.WriteString(t)
	}
	b.WriteString("\n\n")
	if s.Halted {
		b.WriteString(warn.Render("HALTED: "+plain(s.HaltReason)) + "\n\n")
	}
	switch m.tab {
	case tabTrading:
		m.trading(&b)
	case tabStats:
		m.stats(&b)
	case tabSettings:
		m.settingsView(&b)
	}
	b.WriteString("\n")
	if m.message != "" {
		b.WriteString(warn.Render(plain(m.message)) + "\n")
	}
	b.WriteString(faint.Render("k kill switch · f flatten · r resume · 1-3 tabs · q quit · status: " + plain(s.Status)))
	return b.String()
}

// plain keeps printable text only: errors of the broker and answers of the
// advisor come from outside and must not drive the terminal.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func (m Model) trading(b *strings.Builder) {
	s := m.state
	t := s.Last
	fmt.Fprintf(b, "last %d  bid %d  ask %d\n", t.Last, t.Bid, t.Ask)
	limit := s.Limits.MaxDailyLoss
	used := min(max(-(s.Day.Realized+s.OpenResult), 0), limit)
	fmt.Fprintf(b, "day %s  trades %d/%d  losses in a row %d/%d  daily loss used %s of %s\n",
		money(s.Day.Realized), s.Day.Trades, s.Limits.MaxTrades, s.Day.ConsecutiveLosses, s.Limits.MaxConsecutiveLosses, used, limit)
	b.WriteString(bar(used, limit) + "\n\n")

	b.WriteString(title.Render("Position") + "\n")
	if p := s.Position; p != nil {
		fmt.Fprintf(b, "%s %d × %s at %d  stop %d  target %d  open %s  since %s\n",
			strings.ToUpper(p.Plan.Side.String()), p.Plan.Contracts, p.Symbol, p.Plan.Entry, p.Plan.Stop, p.Plan.Target,
			money(s.OpenResult), p.OpenedAt.In(config.Brasilia).Format("15:04:05"))
	} else {
		b.WriteString("flat\n")
	}
	b.WriteString("\n" + title.Render("Signs") + fmt.Sprintf("  %s %d%%", s.Assessment.Direction, s.Assessment.Score))
	if s.Assessment.Agree {
		b.WriteString(good.Render("  all agree"))
	}
	b.WriteString("\n")
	for _, f := range s.Assessment.Frames {
		fmt.Fprintf(b, "%-4s", f.Frame)
		if !f.Ready {
			b.WriteString(faint.Render(" too little history"))
		}
		for _, v := range f.Votes {
			fmt.Fprintf(b, " %s", vote(v))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n" + title.Render("Decisions") + "\n")
	for i, d := range s.Decisions {
		if i == 8 {
			break
		}
		line := fmt.Sprintf("%s %-7s %s", d.At.In(config.Brasilia).Format("15:04:05"), d.Outcome, d.Reason)
		if d.Advice != nil {
			line += fmt.Sprintf(" · %s %s %d%%: %s", d.Advice.Model, d.Advice.Direction, d.Advice.Confidence, d.Advice.Reasons)
		}
		if d.AdviceErr != "" {
			line += " · " + d.AdviceErr
		}
		b.WriteString(cut(plain(line), m.width) + "\n")
	}
}

func vote(v signal.Vote) string {
	name := string(v.Check)
	switch v.Direction {
	case signal.Long:
		return good.Render("▲" + name)
	case signal.Short:
		return bad.Render("▼" + name)
	}
	return faint.Render("·" + name)
}

func bar(used, limit risk.Money) string {
	const width = 30
	n := 0
	if limit > 0 {
		n = int(used * width / limit)
	}
	style := good
	if n >= width*2/3 {
		style = bad
	}
	return style.Render(strings.Repeat("█", n)) + faint.Render(strings.Repeat("░", width-n))
}

func cut(s string, width int) string {
	if r := []rune(s); width > 10 && len(r) > width {
		return string(r[:width-1]) + "…"
	}
	return s
}

func (m Model) stats(b *strings.Builder) {
	s := m.state
	statsBlock(b, "Today", s.Today)
	b.WriteString("\n")
	statsBlock(b, "All "+s.Mode+" trades", s.All)
	b.WriteString("\n" + title.Render("Trades of today") + "\n")
	for _, t := range s.TodayTrades {
		b.WriteString(tradeLine(t) + "\n")
	}
	if len(s.TodayTrades) == 0 {
		b.WriteString("none yet\n")
	}
}

func statsBlock(b *strings.Builder, name string, s trade.Stats) {
	b.WriteString(title.Render(name) + "\n")
	fmt.Fprintf(b, "trades %d  wins %d  losses %d  win rate %.1f%%  loss rate %.1f%%\n", s.Trades, s.Wins, s.Losses, s.WinRate, s.LossRate)
	fmt.Fprintf(b, "net %s  gross profit %s  gross loss %s\n", money(s.Net), s.GrossProfit, s.GrossLoss)
	fmt.Fprintf(b, "average win %s  average loss %s  payoff %.2f  profit factor %.2f\n", s.AverageWin, s.AverageLoss, s.Payoff, s.ProfitFactor)
	fmt.Fprintf(b, "best %s  worst %s  max drawdown %s\n", s.Best, s.Worst, s.MaxDrawdown)
}

func tradeLine(t trade.Trade) string {
	return fmt.Sprintf("%s–%s %-5s %d × %d → %d  %-14s %s",
		t.OpenedAt.In(config.Brasilia).Format("15:04"), t.ClosedAt.In(config.Brasilia).Format("15:04"),
		t.Plan.Side, t.Plan.Contracts, t.Plan.Entry, t.Exit, t.ExitReason, money(t.Net))
}

func (m Model) settingsView(b *strings.Builder) {
	b.WriteString(faint.Render("↑↓ choose · enter edit · esc cancel. Risk applies at once when flat; the rest on the next start.") + "\n\n")
	for i, f := range fields {
		value := f.get(m.settings)
		if m.editing && i == m.field {
			value = m.input + "▏"
		}
		line := fmt.Sprintf("%-28s %s", f.label, value)
		if i == m.field {
			line = chosen.Render(line)
		}
		b.WriteString(line + "\n")
	}
}
