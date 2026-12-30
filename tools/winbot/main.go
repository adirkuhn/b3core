// Command winbot trades the mini index future of B3 from the computer of the
// trader, next to a logged-in MetaTrader 5. It runs in simulation unless
// winbot.yaml says live and the trader confirms it at the start.
//
//	winbot [-config winbot.yaml] [-no-screen]   trade; every setting and key is set in the app
//	winbot init                 write a winbot.yaml with cautious defaults
//	winbot save-key claude      keep an API key in the Windows Credential Manager
//	winbot replay -day YYYY-MM-DD
//	winbot fetch -weeks 8           record the past sessions from MetaTrader 5
//	winbot backtest -from YYYY-MM-DD -to YYYY-MM-DD [-try "reward_risk=2"]...
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	signs "github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/advisor"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/config"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/journal"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/keystore"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/mt5"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/recording"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/simbroker"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/tui"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "winbot:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	cmd := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("winbot", flag.ContinueOnError)
	path := fs.String("config", "winbot.yaml", "settings file")
	noScreen := fs.Bool("no-screen", false, "log to the terminal instead of the screen")
	day := fs.String("day", "", "recorded day to replay, YYYY-MM-DD")
	from := fs.String("from", "", "first day of the backtest, YYYY-MM-DD")
	to := fs.String("to", "", "last day of the backtest, YYYY-MM-DD")
	weeks := fs.Int("weeks", 8, "weeks of past sessions to fetch")
	var tries tryList
	strategies := fs.Bool("strategies", false, "also backtest each strategy saved in winbot.yaml")
	cpuProfile := fs.String("cpuprofile", "", "write a CPU profile of the backtest to this file")
	fs.Var(&tries, "try", `settings to try in the backtest, such as "reward_risk=2 max_stop_points=450"; may repeat`)
	if err := fs.Parse(args); err != nil {
		return err
	}
	switch cmd {
	case "init":
		if _, err := os.Stat(*path); err == nil {
			return fmt.Errorf("%s exists: edit it or remove it first", *path)
		}
		if err := config.Save(*path, config.Default()); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Wrote %s in simulation mode. Review the risk, then run winbot save-key claude.\n", *path)
		return nil
	case "save-key":
		if fs.NArg() != 1 {
			return errors.New("usage: winbot save-key claude|gemini")
		}
		return keystore.Save(fs.Arg(0))
	case "replay":
		return replay(*path, *day, stdout)
	case "backtest":
		if *cpuProfile != "" {
			f, err := os.Create(*cpuProfile)
			if err != nil {
				return err
			}
			defer f.Close()
			if err := pprof.StartCPUProfile(f); err != nil {
				return err
			}
			defer pprof.StopCPUProfile()
		}
		return backtest(*path, *from, *to, tries, *strategies, stdout)
	case "fetch":
		return fetch(*path, *weeks, stdout)
	case "":
		return runBot(*path, *noScreen, stdin, stdout)
	}
	return fmt.Errorf("unknown command %q", cmd)
}

func load(path string) (config.Settings, error) {
	s, err := config.Load(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, fmt.Errorf("no %s: run winbot init", path)
	}
	return s, err
}

func newAdvisor(s config.Settings) (application.Advisor, error) {
	switch s.Advisor.Provider {
	case "none":
		return nil, nil
	case "claude":
		key, err := keystore.Load("claude")
		if err != nil {
			return nil, err
		}
		return advisor.NewClaude(key, s.Advisor.Model, s.Advisor.Effort)
	case "gemini":
		key, err := keystore.Load("gemini")
		if err != nil {
			return nil, err
		}
		return advisor.NewGemini(key, s.Advisor.Model, "")
	}
	return nil, fmt.Errorf("unknown advisor %q", s.Advisor.Provider)
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// confirmLive asks the trader to type LIVE before real orders, when the bot
// runs without the screen.
func confirmLive(stdin io.Reader, stdout io.Writer, s config.Settings) error {
	limits, _ := s.Limits()
	fmt.Fprintln(stdout, "\n*** LIVE MODE: the bot will send REAL orders to the account of this MetaTrader 5. ***")
	fmt.Fprintf(stdout, "Risk per trade %s, max daily loss %s, at most %d contracts.\n", limits.RiskPerTrade, limits.MaxDailyLoss, limits.MaxContracts)
	fmt.Fprint(stdout, "Type LIVE to go on: ")
	line, _ := bufio.NewReader(stdin).ReadString('\n')
	if strings.TrimSpace(line) != "LIVE" {
		return errors.New("live mode not confirmed")
	}
	return nil
}

func openLog(dir string, toTerminal bool, stdout io.Writer) (*slog.Logger, func(), error) {
	if toTerminal {
		return slog.New(slog.NewTextHandler(stdout, nil)), func() {}, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "winbot.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, nil, err
	}
	return slog.New(slog.NewTextHandler(f, nil)), func() { _ = f.Close() }, nil
}

// botRunner starts and stops the engine for the app.
type botRunner struct {
	ctx context.Context
	log *slog.Logger

	cancel  context.CancelFunc
	done    chan error
	cleanup func()
}

// Start builds and runs the engine with the settings as saved.
func (r *botRunner) Start(s config.Settings, liveConfirmed bool) (tui.Controller, error) {
	switch {
	case s.Mode == config.Replay:
		return nil, errors.New("mode replay runs from the command line: winbot replay -day YYYY-MM-DD")
	case s.Mode == config.Live && !liveConfirmed:
		return nil, errors.New("live mode not confirmed")
	}
	engine, cleanup, err := startBot(r.ctx, s, r.log)
	if err != nil {
		r.log.Error("start", "err", err)
		return nil, err
	}
	ctx, cancel := context.WithCancel(r.ctx)
	r.cancel, r.cleanup, r.done = cancel, cleanup, make(chan error, 1)
	go func() { r.done <- engine.Run(ctx) }()
	r.log.Info("started", "mode", s.Mode)
	return engine, nil
}

// Stop ends the engine and closes the bridge.
func (r *botRunner) Stop() {
	if r.cancel == nil {
		return
	}
	r.cancel()
	if err := <-r.done; err != nil {
		r.log.Error("run", "err", err)
	}
	r.cleanup()
	r.cancel = nil
}

func runBot(path string, noScreen bool, stdin io.Reader, stdout io.Writer) error {
	first := ""
	s, err := config.Load(path)
	if errors.Is(err, os.ErrNotExist) {
		s = config.Default()
		if err := config.Save(path, s); err != nil {
			return err
		}
		first = "First start: cautious defaults in simulation. Set the API key of the advisor and check the settings, then press s to start."
	} else if err != nil {
		return err
	}
	log, closeLog, err := openLog(s.DataDir, noScreen, stdout)
	if err != nil {
		return err
	}
	defer closeLog()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	runner := &botRunner{ctx: ctx, log: log}
	defer runner.Stop()

	if noScreen {
		live := s.Mode == config.Live
		if live {
			if err := confirmLive(stdin, stdout, s); err != nil {
				return err
			}
		}
		if _, err := runner.Start(s, live); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
		case err := <-runner.done:
			runner.cancel = nil
			runner.cleanup()
			return err
		}
		return nil
	}
	save := func(next config.Settings) error { return config.Save(path, next) }
	export := func() (string, error) {
		cur, err := config.Load(path)
		if err != nil {
			return "", err
		}
		return journal.ExportFile(cur.DataDir, cur.Mode, config.Brasilia, time.Now())
	}
	model := tui.NewApp(nil, runner, s, save, keystore.Credentials{}).WithExport(export)
	if first != "" {
		model = model.Settings(first)
	} else {
		model = model.Begin()
	}
	_, err = tea.NewProgram(model, tea.WithAltScreen()).Run()
	return err
}

// startBot builds the engine: the advisor, the bridge, the broker, the feed
// and the journal. cleanup closes them.
func startBot(ctx context.Context, s config.Settings, log *slog.Logger) (*application.Engine, func(), error) {
	var closers []func()
	cleanup := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}
	fail := func(err error) (*application.Engine, func(), error) {
		cleanup()
		return nil, nil, err
	}
	cfg, err := s.Engine(time.Now())
	if err != nil {
		return fail(err)
	}
	adv, err := newAdvisor(s)
	if err != nil {
		return fail(fmt.Errorf("advisor: %w", err))
	}
	live := s.Mode == config.Live
	client, err := mt5.Start(s.MT5.Python, s.MT5.Bridge, s.MT5.Terminal, live, 30*time.Second, log)
	if err != nil {
		return fail(err)
	}
	closers = append(closers, func() { _ = client.Close() })
	account, err := mt5.Hello(ctx, client)
	if err != nil {
		return fail(fmt.Errorf("MetaTrader 5: %w", err))
	}
	offset := time.Duration(s.MT5.ServerOffsetMinutes) * time.Minute
	var broker application.Broker = simbroker.New(market.Points(s.Simulate.SlippagePoints))
	if live {
		if !account.TradeAllowed || !account.Live {
			return fail(errors.New("MetaTrader 5 does not allow trading: turn on Algo Trading"))
		}
		log.Warn("live", "account", account.Mode, "symbol", cfg.Symbol)
		broker = mt5.NewBroker(client, offset, s.MT5.DeviationPoints, time.Second)
	}
	feed := mt5.NewFeed(client, systemClock{}, offset, time.Duration(s.MT5.BacklogMinutes)*time.Minute)
	rec, err := recording.NewRecorder(feed, filepath.Join(s.DataDir, "recordings"), time.Now())
	if err != nil {
		return fail(err)
	}
	closers = append(closers, func() { _ = rec.Close() })
	j, err := journal.Open(s.DataDir, s.Mode)
	if err != nil {
		return fail(err)
	}
	closers = append(closers, func() { _ = j.Close() })
	return application.NewEngine(cfg, rec, systemClock{}, broker, adv, j, log), cleanup, nil
}

func replay(path, day string, stdout io.Writer) error {
	s, err := load(path)
	if err != nil {
		return err
	}
	if day == "" {
		return errors.New("name the day: winbot replay -day YYYY-MM-DD")
	}
	adv, err := newAdvisor(s)
	if err != nil {
		return fmt.Errorf("advisor: %w (set advisor.provider to none to replay on the signs alone)", err)
	}
	r, err := replayDay(s, day, adv)
	if err != nil {
		return err
	}
	trades, opened := r.trades, 0
	for _, d := range r.decisions {
		if d.Outcome == application.OutcomeOpened {
			opened++
		}
	}
	fmt.Fprintf(stdout, "Replay of %s on %s: %d checks, %d entries.\n", day, r.symbol, len(r.decisions), opened)
	for _, t := range trades {
		fmt.Fprintf(stdout, "%s %s %d × %d → %d %s %s\n", t.OpenedAt.In(config.Brasilia).Format("15:04"), t.Plan.Side, t.Plan.Contracts, t.Plan.Entry, t.Exit, t.ExitReason, t.Net)
	}
	st := trade.Summarize(trades)
	fmt.Fprintf(stdout, "Net %s, win rate %.1f%%, profit factor %.2f, max drawdown %s.\n", st.Net, st.WinRate, st.ProfitFactor, st.MaxDrawdown)
	fmt.Fprint(stdout, whyNot(r.decisions))
	return nil
}

// day is what the replay of a recorded day gave.
type dayResult struct {
	symbol    string
	trades    []trade.Trade
	decisions []application.Decision
}

// replayDay runs the engine on a recorded day, in the memory journal.
func replayDay(s config.Settings, day string, adv application.Advisor) (dayResult, error) {
	feed, err := recording.OpenReplay(filepath.Join(s.DataDir, "recordings"), day)
	if err != nil {
		return dayResult{}, err
	}
	return replayFeed(s, day, feed, adv, nil)
}

// replayFeed runs the engine on a day played by a replay.
func replayFeed(s config.Settings, day string, feed *recording.Replay, adv application.Advisor, shared *signs.Signs) (dayResult, error) {
	s.Mode = config.Replay
	t, _ := time.ParseInLocation(time.DateOnly, day, config.Brasilia)
	cfg, err := s.Engine(t.Add(12 * time.Hour))
	if err != nil {
		return dayResult{}, err
	}
	cfg.Unwatched, cfg.Signs = true, shared
	mem := journal.NewMemory()
	engine := application.NewEngine(cfg, feed, feed, simbroker.New(market.Points(s.Simulate.SlippagePoints)), adv, mem, nil)
	if err := engine.Run(context.Background()); err != nil {
		return dayResult{}, err
	}
	engine.Finish(context.Background())
	trades, _ := mem.Trades(context.Background())
	return dayResult{symbol: cfg.Symbol, trades: trades, decisions: mem.Decisions()}, nil
}

// numberToken is a word that is only a number, such as 75.0 or 36%.
var numberToken = regexp.MustCompile(`^[-+]?[\d.,]+%?$`)

// kind is a reason or a sign without its numbers, to count alike ones.
func kind(text string) string {
	words := strings.Fields(text)
	for i, w := range words {
		if numberToken.MatchString(w) {
			return strings.Join(words[:i], " ")
		}
	}
	return text
}

// tally counts why the checks of a replay did not enter, and the signs that
// stood against most often.
type tally struct{ reasons, against map[string]int }

func (t *tally) add(ds []application.Decision) {
	if t.reasons == nil {
		t.reasons, t.against = map[string]int{}, map[string]int{}
	}
	for _, d := range ds {
		if d.Outcome == application.OutcomeOpened {
			continue
		}
		t.reasons[kind(d.Reason)]++
		for _, a := range d.Against {
			t.against[strings.SplitN(a, ":", 2)[0]]++
		}
	}
}

func (t *tally) String() string {
	return "Why not: " + top(t.reasons) + "\nAgainst most: " + top(t.against) + "\n"
}

func whyNot(ds []application.Decision) string {
	var t tally
	t.add(ds)
	return t.String()
}

// top lists the counts, the largest first, at most six.
func top(counts map[string]int) string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	var parts []string
	for _, k := range keys[:min(6, len(keys))] {
		parts = append(parts, fmt.Sprintf("%s %d", k, counts[k]))
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, "; ")
}
