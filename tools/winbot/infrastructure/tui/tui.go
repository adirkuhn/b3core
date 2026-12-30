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

// Runner starts and stops the bot from the app, with the settings as saved.
// A live start needs the trader to have typed LIVE.
type Runner interface {
	Start(s config.Settings, liveConfirmed bool) (Controller, error)
	Stop()
}

// KeyStore keeps the API keys of the advisors, out of winbot.yaml.
type KeyStore interface {
	Has(provider string) bool
	Store(provider, key string) error
}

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
	height   int
	keys     KeyStore
	runner   Runner

	export func() (string, error)

	// typingLive waits for LIVE before a live start.
	typingLive bool

	field   int
	editing bool
	input   string
	// box is the box of a frame row at the cursor, and kept the signs of
	// each frame turned off, so that it turns on again with them.
	box  int
	kept map[string][]string
}

// New builds the screen.
func New(ctl Controller, settings config.Settings, save SaveFunc, keys KeyStore) Model {
	return NewApp(ctl, nil, settings, save, keys)
}

// NewApp builds the screen with a runner, so that the bot starts and restarts
// inside it. ctl is nil while the bot is not running.
func NewApp(ctl Controller, runner Runner, settings config.Settings, save SaveFunc, keys KeyStore) Model {
	m := Model{ctl: ctl, runner: runner, settings: settings, save: save, keys: keys, width: 100, height: 40}
	m.state = m.read()
	return m
}

// read is what the bot knows, or the settings while it is not running.
func (m Model) read() application.State {
	if m.ctl != nil {
		return m.ctl.State()
	}
	limits, _ := m.settings.Limits()
	now := time.Now()
	return application.State{Mode: m.settings.Mode, Symbol: m.settings.SymbolOn(now), Now: now, Limits: limits, Status: "not running: press s to start"}
}

// WithExport lets e write every trade to a CSV file; it returns the path.
func (m Model) WithExport(export func() (string, error)) Model {
	m.export = export
	return m
}

// Begin starts the bot when the app opens, unless it is live, which waits for
// s and LIVE typed.
func (m Model) Begin() Model {
	if m.runner == nil {
		return m
	}
	if m.settings.Mode == config.Live {
		m.message = "live mode: press s and type LIVE to start"
		return m
	}
	m.start(false)
	return m
}

// start stops the bot if it runs and starts it with the saved settings.
func (m *Model) start(liveConfirmed bool) {
	if m.ctl != nil {
		m.runner.Stop()
		m.ctl = nil
	}
	c, err := m.runner.Start(m.settings, liveConfirmed)
	if err != nil {
		m.state = m.read()
		m.tab, m.message = tabSettings, "The bot did not start: "+err.Error()
		return
	}
	m.ctl = c
	m.state = m.read()
	m.tab, m.message = tabTrading, "started in "+m.settings.Mode
}

// Settings opens on the settings tab, as at the first start or when the bot
// could not start.
func (m Model) Settings(message string) Model {
	m.tab, m.message = tabSettings, message
	return m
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
		m.state = m.read()
		return m, refresh()
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m Model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.typingLive {
		return m.liveKey(k)
	}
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
		if m.ctl == nil && action != confirmQuit {
			m.message = "the bot is not running"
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
	case "e":
		if m.export == nil {
			return m, nil
		}
		if path, err := m.export(); err != nil {
			m.message = "export failed: " + err.Error()
		} else {
			m.message = "trades exported to " + path
		}
	case "s":
		switch {
		case m.runner == nil:
		case m.state.Position != nil:
			m.message = "close the position before restarting"
		case m.settings.Mode == config.Live:
			limits, _ := m.settings.Limits()
			m.typingLive, m.input = true, ""
			m.message = fmt.Sprintf("LIVE: real orders, risk %s a trade, %s a day, %d contracts at most. type LIVE and enter, esc cancels",
				limits.RiskPerTrade, limits.MaxDailyLoss, limits.MaxContracts)
		default:
			m.start(false)
		}
	case "r":
		if m.ctl == nil {
			return m, nil
		}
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
	case "left":
		if m.tab == tabSettings && fields[m.field].frame != "" && m.box > 0 {
			m.box--
		}
	case "right":
		if m.tab == tabSettings && fields[m.field].frame != "" && m.box < boxes-1 {
			m.box++
		}
	case "enter", " ":
		if m.tab == tabSettings && fields[m.field].frame != "" {
			m.flipBox()
			return m, nil
		}
		if key == " " {
			return m, nil
		}
		if m.tab == tabSettings {
			f := fields[m.field]
			if f.risk && m.state.Position != nil {
				m.message = "close the position before changing the risk"
				return m, nil
			}
			switch {
			case f.choices != nil || f.options != nil:
				m.message = m.commit(f, f.next(m.settings))
			case f.key != "":
				m.editing, m.input = true, ""
			default:
				m.editing, m.input = true, f.get(m.settings)
			}
		}
	}
	return m, nil
}

func (m Model) liveKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.Type {
	case tea.KeyEsc:
		m.typingLive, m.message = false, "cancelled"
	case tea.KeyEnter:
		m.typingLive = false
		if m.input != "LIVE" {
			m.message = "live mode not confirmed"
			return m, nil
		}
		m.start(true)
	case tea.KeyBackspace:
		if r := []rune(m.input); len(r) > 0 {
			m.input = string(r[:len(r)-1])
		}
	case tea.KeyRunes:
		if len(m.input) < 10 {
			m.input += string(k.Runes)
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
		f := fields[m.field]
		if f.key != "" {
			m.message = m.storeKey(f.key, m.input)
			m.input = ""
		} else {
			m.message = m.commit(f, m.input)
		}
	case tea.KeyBackspace:
		if r := []rune(m.input); len(r) > 0 {
			m.input = string(r[:len(r)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		limit := 200
		if fields[m.field].key != "" {
			limit = 600
		}
		if len(m.input)+len(string(k.Runes)) <= limit {
			m.input += string(k.Runes)
		}
	}
	return m, nil
}

// flipBox flips the box at the cursor of a frame row and saves it.
func (m *Model) flipBox() {
	f := fields[m.field]
	before, on := m.settings.Signals.Frames[f.frame]
	value, err := flip(m.settings, f.frame, m.box, m.kept[f.frame])
	if err != nil {
		m.message = "not saved: " + err.Error()
		return
	}
	m.message = m.commit(f, value)
	if _, still := m.settings.Signals.Frames[f.frame]; on && !still {
		if m.kept == nil {
			m.kept = map[string][]string{}
		}
		m.kept[f.frame] = before
	}
}

// storeKey keeps an API key; it is never shown or written to the file.
func (m *Model) storeKey(provider, key string) string {
	if m.keys == nil {
		return "no key store"
	}
	if err := m.keys.Store(provider, strings.TrimSpace(key)); err != nil {
		return "key not saved: " + err.Error()
	}
	return provider + " key saved in the Credential Manager: applies on the next start"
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
	if m.save == nil {
		return "not saved: no settings file"
	}
	if err := m.save(next); err != nil {
		return "not saved: " + err.Error()
	}
	m.settings = next
	if !f.risk || m.ctl == nil {
		return "saved: press s to start or restart with it"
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
	if m.typingLive {
		b.WriteString("> " + plain(m.input) + "▏\n")
	}
	b.WriteString(faint.Render("s start · k kill switch · f flatten · r resume · 1-3 tabs · q quit · status: " + plain(s.Status)))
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
		if len(d.Against) > 0 {
			line += " · against: " + strings.Join(d.Against, "; ")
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
	analysis(b, s.Analysis)
}

// analysis shows what works and what does not, over every trade of the mode.
func analysis(b *strings.Builder, a trade.Analysis) {
	b.WriteString("\n" + title.Render("What works") + faint.Render("  e export every trade to CSV, with the signs and the advice at the entry") + "\n")
	groups := []struct {
		name   string
		groups []trade.Group
	}{{"By exit", a.ByExit}, {"By hour", a.ByHour}, {"By side", a.BySide}, {"By AI confidence", a.ByConfidence}}
	for _, g := range groups {
		if len(g.groups) == 0 {
			continue
		}
		parts := make([]string, 0, len(g.groups))
		for _, x := range g.groups {
			parts = append(parts, fmt.Sprintf("%s %d · %.0f%% · %s", x.Key, x.Stats.Trades, x.Stats.WinRate, money(x.Stats.Net)))
		}
		fmt.Fprintf(b, "%-17s %s\n", g.name, strings.Join(parts, "   "))
	}
	fmt.Fprintf(b, "losers went %.1fR in favour on average; %d losers were 1R up before the stop\n", a.LoserFavorableR, a.LosersUpOneR)
	fmt.Fprintf(b, "winners went %.1fR against on average · %.0f minutes a trade\n", a.WinnerAdverseR, a.AverageMinutes)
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
	b.WriteString(faint.Render("↑↓ choose · enter edit or next choice · ←→ and space mark the signs of a frame · esc cancel. Risk applies at once when flat; the rest on the next start.") + "\n\n")
	// Leave room for the header, the help and the footer.
	rows := max(m.height-10, 5)
	first := min(max(m.field-rows/2, 0), max(len(fields)-rows, 0))
	section := ""
	if first > 0 {
		section = fields[first-1].section
	}
	for i := first; i < len(fields) && i < first+rows; i++ {
		f := fields[i]
		if f.section != section {
			section = f.section
			b.WriteString(title.Render(section) + "\n")
		}
		value := m.value(f)
		if f.frame != "" {
			cursor := -1
			if i == m.field {
				cursor = m.box
			}
			value = row(m.settings, f.frame, cursor)
		}
		if m.editing && i == m.field {
			value = m.input
			if f.key != "" {
				value = strings.Repeat("•", min(len([]rune(m.input)), 20))
			}
			value += "▏"
		}
		if f.detail != nil && f.detail(m.settings) != "" {
			value += " = " + f.detail(m.settings)
		}
		if choices := f.choicesOf(m.settings); choices != nil {
			value += faint.Render("  (" + strings.Join(choices, " / ") + ")")
		}
		mark := "  "
		if i == m.field {
			mark = "▶ "
		}
		line := fmt.Sprintf("%s%-32s %s", mark, f.label, plain(value))
		if i == m.field {
			line = chosen.Render(line)
		}
		b.WriteString(line + "\n")
	}
}

func (m Model) value(f field) string {
	if f.key == "" {
		return f.get(m.settings)
	}
	if m.keys != nil && m.keys.Has(f.key) {
		return "saved"
	}
	return "not saved"
}
