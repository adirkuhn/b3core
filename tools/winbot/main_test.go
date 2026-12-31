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
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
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

func TestTheBacktestSumsTheDaysAndComparesTries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "winbot.yaml")
	s := config.Default()
	s.DataDir = filepath.Join(dir, "data")
	s.Advisor.Provider = "claude" // the backtest leaves the advisor out
	s.Signals.MaxVWAPATR, s.Signals.RSILimit = 0, 0
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	record(t, s.DataDir)
	_ = os.MkdirAll(filepath.Join(s.DataDir, "recordings", "notes"), 0o700)

	var out bytes.Buffer
	err := run([]string{"backtest", "-config", path, "-from", "2026-12-01", "-to", "2026-12-31",
		"-try", "reward_risk=1,5", "-try", "reward_risk=2 max_stop_points=450"}, nil, &out)
	if err != nil {
		t.Fatalf("backtest: %v\n%s", err, out.String())
	}
	got := out.String()
	for _, want := range []string{"Backtest of 1 day from 2026-12-29 to 2026-12-29", "without the advisor",
		"\ncurrent ", "\nreward_risk=1,5 ", "\nreward_risk=2 max_stop_points=450 ", "By month (net, then the sum from the first month)", "per day", "worst day", "best day", "trades/month", "contracts", "2026-12", "By hour", "By side", "By exit", "Why not:", "2026-12-29"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	var trades int
	for _, line := range strings.Split(got, "\n") {
		if strings.HasPrefix(line, "current ") {
			_, _ = fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, "current")), "%d", &trades)
		}
	}
	if trades == 0 {
		t.Errorf("no trades in the current settings:\n%s", got)
	}
	if err := run([]string{"backtest", "-config", path, "-from", "2026-12-01", "-to", "2026-12-31", "-try", "magic_number=1"}, nil, &out); err == nil {
		t.Error("a setting that cannot be tried was taken")
	}

	// Each run is kept to compare: its report with the settings of each try,
	// a copy of the settings file, and a row a try in the summary.
	kept := filepath.Join(s.DataDir, "backtests")
	reports, _ := filepath.Glob(filepath.Join(kept, "*-report.txt"))
	copies, _ := filepath.Glob(filepath.Join(kept, "*-winbot.yaml"))
	if len(reports) != 1 || len(copies) != 1 {
		t.Fatalf("kept %v and %v", reports, copies)
	}
	report, _ := os.ReadFile(reports[0])
	for _, want := range []string{"Backtest of 1 day", "Settings of each try:", "reward_risk=2 max_stop_points=450", "By day:"} {
		if !strings.Contains(string(report), want) {
			t.Errorf("no %q in the report kept:\n%s", want, report)
		}
	}
	if !strings.Contains(got, "Kept in ") {
		t.Errorf("the run does not tell where it was kept:\n%s", got)
	}
	time.Sleep(1100 * time.Millisecond) // a run a second
	if err := run([]string{"backtest", "-config", path, "-from", "2026-12-01", "-to", "2026-12-31"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	summary, err := os.ReadFile(filepath.Join(kept, "summary.csv"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(summary)), "\n")
	if len(lines) != 1+3+1 || lines[0] != "run;from;to;days;try;changes;trades;win%;net;pf;max drawdown;days+;per day;worst day;best day;trades/month;contracts" {
		t.Errorf("summary =\n%s", summary)
	}
	if !strings.Contains(lines[3], ";reward_risk=2 max_stop_points=450;reward_risk=2 max_stop_points=450;") {
		t.Errorf("a try row = %s", lines[3])
	}
}

func TestThePastDaysAreTheSessionsBeforeTodayWithTheirContract(t *testing.T) {
	s := config.Default()
	s.Session.Holidays = []string{"2026-12-25"}
	days, err := pastDays(s, 8, time.Date(2026, 12, 30, 15, 0, 0, 0, brt))
	if err != nil {
		t.Fatal(err)
	}
	if len(days) == 0 || days[0].Date != "2026-11-04" || days[len(days)-1].Date != "2026-12-29" {
		t.Fatalf("days = %v .. %v", days[0], days[len(days)-1])
	}
	contracts := map[string]bool{}
	for _, d := range days {
		if d.Date == "2026-12-25" || d.Date == "2026-12-26" {
			t.Errorf("%s is no session", d.Date)
		}
		if !d.Close.After(d.Open) || d.Open.In(brt).Format("15:04") != s.Session.Open {
			t.Errorf("%s opens %v and closes %v", d.Date, d.Open, d.Close)
		}
		contracts[d.Symbol] = true
	}
	if !contracts["WINZ26"] || !contracts["WING27"] {
		t.Errorf("contracts = %v, want the roll from WINZ26 to WING27", contracts)
	}
	if _, err := pastDays(s, 0, time.Now()); err == nil {
		t.Error("0 weeks taken")
	}
	if _, err := pastDays(s, 105, time.Now()); err != nil {
		t.Errorf("two years refused: %v", err)
	}
	if _, err := pastDays(s, 106, time.Now()); err == nil {
		t.Error("106 weeks taken")
	}
}

func TestTheBacktestComparesTheStrategiesSaved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "winbot.yaml")
	s := config.Default()
	s.DataDir = filepath.Join(dir, "data")
	s.Signals.MaxVWAPATR, s.Signals.RSILimit = 0, 0
	s.Strategies = map[string]string{"near": "reward_risk=1,5", "far": "reward_risk=2"}
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	record(t, s.DataDir)
	var out bytes.Buffer
	if err := run([]string{"backtest", "-config", path, "-from", "2026-12-29", "-to", "2026-12-29", "-strategies"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	summary, _ := os.ReadFile(filepath.Join(s.DataDir, "backtests", "summary.csv"))
	if !strings.Contains(string(summary), ";strategy=far;reward_risk=2;") {
		t.Errorf("the strategy is not spelled out in the summary:\n%s", summary)
	}
	for _, want := range []string{"\nstrategy=far ", "\nstrategy=near "} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
}

func TestTheBacktestTradesStrategiesTogetherUnderOneDailyLoss(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "winbot.yaml")
	s := config.Default()
	s.DataDir = filepath.Join(dir, "data")
	s.Signals.MaxVWAPATR, s.Signals.RSILimit = 0, 0
	s.Strategies = map[string]string{"near": "reward_risk=1,5", "far": "reward_risk=2"}
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	record(t, s.DataDir)
	var out bytes.Buffer
	err := run([]string{"backtest", "-config", path, "-from", "2026-12-29", "-to", "2026-12-29",
		"-try", "strategy=near", "-try", "strategy=far", "-try", "book=near+far book_daily_loss=100000",
		"-try", "book=near+far book_daily_loss=100000 book_max_contracts=1"}, nil, &out)
	if err != nil {
		t.Fatalf("backtest: %v\n%s", err, out.String())
	}
	trades := map[string]int{}
	for _, line := range strings.Split(out.String(), "\n") {
		for _, name := range []string{"strategy=near ", "strategy=far ", "book=near+far book_daily_loss=100000 ", "book=near+far book_daily_loss=100000 book_max_contracts=1 "} {
			if rest, ok := strings.CutPrefix(line, name); ok {
				var n int
				if _, seen := trades[name]; !seen {
					_, _ = fmt.Sscanf(strings.TrimSpace(rest), "%d", &n)
					trades[name] = n
				}
			}
		}
	}
	near, far, book := trades["strategy=near "], trades["strategy=far "], trades["book=near+far book_daily_loss=100000 "]
	one := trades["book=near+far book_daily_loss=100000 book_max_contracts=1 "]
	if near == 0 || book != near+far {
		t.Errorf("book %d trades, want near %d + far %d:\n%s", book, near, far, out.String())
	}
	if one == 0 || one >= book {
		t.Errorf("a book of one contract at a time made %d trades of %d:\n%s", one, book, out.String())
	}
	for _, bad := range []string{"book=near+nowhere", "book=near", "book=near+far book_daily_loss=nothing", "book=near+far reward_risk=2",
		"book=near+far book_daily_loss=1000 book_max_contracts=-1", "book_max_contracts=2"} {
		if err := run([]string{"backtest", "-config", path, "-from", "2026-12-29", "-to", "2026-12-29", "-try", bad}, nil, &out); err == nil {
			t.Errorf("the book %q was taken", bad)
		}
	}
}

func TestTheContractsOfATradeCountTheContractsAdded(t *testing.T) {
	one := trade.Trade{Position: trade.Position{Plan: risk.Plan{Contracts: 1}}}
	two := trade.Trade{Position: trade.Position{Plan: risk.Plan{Contracts: 1}}.Add(130100, time.Time{}).Add(130200, time.Time{})}
	if got := meanContracts([]trade.Trade{one, two}); got != 2 {
		t.Errorf("mean contracts = %v, want 2: one, and one with two added", got)
	}
}

func TestTheDaysOfATryAreSummedByTheirMeanTheWorstAndTheBest(t *testing.T) {
	mean, worst, best := daily([]risk.Money{risk.Reais(100), -risk.Reais(250), 0, risk.Reais(30)})
	if mean != -risk.Cents(3000) || worst != -risk.Reais(250) || best != risk.Reais(100) {
		t.Errorf("daily = %s %s %s", mean, worst, best)
	}
	if mean, worst, best := daily(nil); mean != 0 || worst != 0 || best != 0 {
		t.Errorf("no days = %s %s %s", mean, worst, best)
	}
}
