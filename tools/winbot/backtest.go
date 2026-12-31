package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/config"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/mt5"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/recording"
)

// tryList is the settings a backtest tries, one -try each.
type tryList []string

func (t *tryList) String() string     { return strings.Join(*t, "; ") }
func (t *tryList) Set(v string) error { *t = append(*t, strings.TrimSpace(v)); return nil }

// recordedDays are the days recorded from from to to, the oldest first.
func recordedDays(root, from, to string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("no recordings in %s: run winbot fetch", root)
	}
	var days []string
	for _, e := range entries {
		name := e.Name()
		if _, err := time.Parse(time.DateOnly, name); err != nil || !e.IsDir() || name < from || name > to {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, name, "ticks.csv")); err == nil {
			days = append(days, name)
		}
	}
	sort.Strings(days)
	return days, nil
}

// backtest replays the recorded days with the settings and each try, without
// the advisor, and tells how each did and where the current settings lose.
func backtest(path, from, to string, tries []string, saved bool, terminal io.Writer) error {
	var report bytes.Buffer
	stdout := io.MultiWriter(terminal, &report)
	s, err := load(path)
	if err != nil {
		return err
	}
	if from == "" || to == "" {
		return errors.New("name the days: winbot backtest -from YYYY-MM-DD -to YYYY-MM-DD")
	}
	s.Advisor.Provider = "none" // each answer is a paid call, and answers do not repeat
	root := filepath.Join(s.DataDir, "recordings")
	days, err := recordedDays(root, from, to)
	if err != nil {
		return err
	}
	if len(days) == 0 {
		return fmt.Errorf("no day recorded from %s to %s: run winbot fetch", from, to)
	}
	if saved {
		names := make([]string, 0, len(s.Strategies))
		for n := range s.Strategies {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			tries = append(tries, "strategy="+n)
		}
	}
	sched, err := s.Schedule()
	if err != nil {
		return err
	}
	engine, err := s.Engine(time.Now())
	if err != nil {
		return err
	}
	cost := engine.Limits.CostPerContractSide
	// Each try is a run of the bot, or a book of runs; a strategy is run once
	// for every book and try that names it.
	variants := []string{"current"}
	settings := []config.Settings{s}
	plays := []play{{runs: []int{0}}}
	runOf := map[string]int{}
	run := func(try string) (int, error) {
		if i, ok := runOf[try]; ok {
			return i, nil
		}
		v, err := config.Try(s, try)
		if err != nil {
			return 0, err
		}
		settings = append(settings, v)
		runOf[try] = len(settings) - 1
		return len(settings) - 1, nil
	}
	for _, try := range tries {
		names, limit, most, isBook, err := bookOf(s, try)
		if err != nil {
			return fmt.Errorf("try %q: %w", try, err)
		}
		p := play{limit: limit, most: most, cost: cost}
		if !isBook {
			names = []string{""}
		}
		for _, n := range names {
			one := try
			if isBook {
				one = "strategy=" + n
			}
			i, err := run(one)
			if err != nil {
				return fmt.Errorf("try %q: %w", try, err)
			}
			p.runs = append(p.runs, i)
		}
		variants, plays = append(variants, try), append(plays, p)
	}
	synthetic := 0
	for _, d := range days {
		if _, err := os.Stat(filepath.Join(root, d, "synthetic")); err == nil {
			synthetic++
		}
	}
	plural := "s"
	if len(days) == 1 {
		plural = ""
	}
	fmt.Fprintf(stdout, "Backtest of %d day%s from %s to %s, without the advisor", len(days), plural, days[0], days[len(days)-1])
	if synthetic > 0 {
		fmt.Fprintf(stdout, "; %d built from minute bars, an estimate", synthetic)
	}
	fmt.Fprintln(stdout, ".")
	width := len("settings")
	for _, v := range variants {
		width = max(width, len(v))
	}
	fmt.Fprintf(stdout, "%-*s %6s %6s %14s %6s %14s %5s %12s %12s %12s %12s %9s\n", width, "settings", "trades", "win%", "net", "pf", "max drawdown", "days+", "per day", "worst day", "best day", "trades/month", "contracts")
	perDay := map[string][]trade.Trade{}
	monthly := make([]map[string]risk.Money, len(plays))
	all := make([][]trade.Trade, len(plays))
	up := make([]int, len(plays))
	nets := make([][]risk.Money, len(plays))
	for i := range monthly {
		monthly[i] = map[string]risk.Money{}
	}
	var why tally
	for _, d := range days {
		// Each day is read once, and every try plays it at once, one a core.
		results, err := replayAll(settings, root, d)
		if err != nil {
			return err
		}
		for i, p := range plays {
			trades := p.trades(results, sched.Day)
			all[i] = append(all[i], trades...)
			net := trade.Summarize(trades).Net
			monthly[i][d[:7]] += net
			nets[i] = append(nets[i], net)
			if net > 0 {
				up[i]++
			}
		}
		perDay[d] = results[0].trades
		why.add(results[0].decisions)
	}
	current := all[0]
	rows := make([]recording.BacktestRow, len(plays))
	for i := range plays {
		st := trade.Summarize(all[i])
		mean, worst, best := daily(nets[i])
		perMonth, contracts := float64(st.Trades)/float64(len(monthly[i])), meanContracts(all[i])
		rows[i] = recording.BacktestRow{Try: variants[i], Changes: changesOf(s, variants[i]), Trades: st.Trades, DaysUp: up[i],
			WinRate: st.WinRate, ProfitFactor: st.ProfitFactor, Net: st.Net, MaxDrawdown: st.MaxDrawdown,
			PerDay: mean, WorstDay: worst, BestDay: best, TradesPerMonth: perMonth, Contracts: contracts}
		fmt.Fprintf(stdout, "%-*s %6d %6.1f %14s %6.2f %14s %5d %12s %12s %12s %12.1f %9.2f\n", width, variants[i], st.Trades, st.WinRate, st.Net, st.ProfitFactor, st.MaxDrawdown, up[i], mean, worst, best, perMonth, contracts)
	}
	months(stdout, variants, width, days, monthly)
	a := trade.Analyze(current, config.Brasilia)
	fmt.Fprintln(stdout, "\nThe current settings:")
	groups(stdout, "By hour", a.ByHour)
	groups(stdout, "By side", a.BySide)
	groups(stdout, "By exit", a.ByExit)
	if len(current) > 0 {
		fmt.Fprintf(stdout, "Losers a full stop in profit first: %d. Losers went %.2f stops in favour, winners %.2f against, %.0f minutes a trade.\n",
			a.LosersUpOneR, a.LoserFavorableR, a.WinnerAdverseR, a.AverageMinutes)
	}
	fmt.Fprint(stdout, why.String())
	fmt.Fprintln(stdout, "By day:")
	for _, d := range days {
		st := trade.Summarize(perDay[d])
		fmt.Fprintf(stdout, "  %s %3d trades %14s\n", d, st.Trades, st.Net)
	}
	fmt.Fprintln(stdout, "\nSettings of each try:")
	for _, r := range rows {
		fmt.Fprintf(stdout, "  %s: %s\n", r.Try, cmp.Or(r.Changes, "the settings file as it is"))
	}
	file, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	kept, err := recording.KeepBacktest(filepath.Join(s.DataDir, "backtests"), recording.BacktestRun{
		At: time.Now(), From: days[0], To: days[len(days)-1], Days: len(days),
		Report: report.Bytes(), Settings: file, Rows: rows,
	})
	if err != nil {
		return fmt.Errorf("keep the backtest: %w", err)
	}
	fmt.Fprintf(terminal, "Kept in %s, with a row a try in summary.csv.\n", kept)
	return nil
}

// months prints the net of each month of each try, and below it the sum
// from the first month, as an account that began at zero would hold.
func months(w io.Writer, variants []string, width int, days []string, monthly []map[string]risk.Money) {
	var names []string
	for _, d := range days {
		if n := len(names); n == 0 || names[n-1] != d[:7] {
			names = append(names, d[:7])
		}
	}
	fmt.Fprintf(w, "\nBy month (net, then the sum from the first month):\n%-*s", width, "settings")
	for _, m := range names {
		fmt.Fprintf(w, " %14s", m)
	}
	fmt.Fprintln(w)
	for i, v := range variants {
		var sum risk.Money
		net, total := fmt.Sprintf("%-*s", width, v), fmt.Sprintf("%-*s", width, "")
		for _, m := range names {
			sum += monthly[i][m]
			net += fmt.Sprintf(" %14s", monthly[i][m])
			total += fmt.Sprintf(" %14s", "= "+sum.String())
		}
		fmt.Fprintln(w, net)
		fmt.Fprintln(w, total)
	}
}

func groups(w io.Writer, title string, gs []trade.Group) {
	parts := make([]string, 0, len(gs))
	for _, g := range gs {
		parts = append(parts, fmt.Sprintf("%s %d %.0f%% %s", g.Key, g.Stats.Trades, g.Stats.WinRate, g.Stats.Net))
	}
	if len(parts) == 0 {
		parts = append(parts, "no trades")
	}
	fmt.Fprintf(w, "%s: %s\n", title, strings.Join(parts, "; "))
}

// play is a try of a backtest: the trades of one run, or of a book of runs
// traded together under one daily loss, limit, above 0, and at most most
// contracts open, at cost a contract a side.
type play struct {
	runs        []int
	limit, cost risk.Money
	most        int
}

// trades are the trades of the play on a day, from the results of each run.
func (p play) trades(results []dayResult, dayOf func(time.Time) string) []trade.Trade {
	if p.limit == 0 {
		return results[p.runs[0]].trades
	}
	slots := make([][]trade.Trade, len(p.runs))
	for i, r := range p.runs {
		slots[i] = results[r].trades
	}
	return trade.Book(slots, p.limit, p.most, p.cost, dayOf)
}

// bookOf reads a try of strategies traded together, as
// book=a+b+c book_daily_loss=1200 book_max_contracts=4: two or more saved
// strategies, a slot each, the loss of a day that stops them all, and the
// most contracts open across them, none when 0. A try without book= is not
// a book.
func bookOf(s config.Settings, try string) (names []string, limit risk.Money, most int, isBook bool, err error) {
	var other []string
	mentioned := false
	for _, pair := range strings.Fields(try) {
		switch key, value, _ := strings.Cut(pair, "="); key {
		case "book":
			isBook, names = true, strings.Split(value, "+")
		case "book_daily_loss":
			mentioned = true
			if limit, err = risk.ParseMoney(value); err != nil {
				return nil, 0, 0, true, fmt.Errorf("book_daily_loss: %w", err)
			}
		case "book_max_contracts":
			mentioned = true
			if most, err = strconv.Atoi(value); err != nil || most < 0 || most > 100 {
				return nil, 0, 0, true, errors.New("book_max_contracts must be a whole number from 0 to 100")
			}
		default:
			other = append(other, pair)
		}
	}
	switch {
	case !isBook && !mentioned:
		return nil, 0, 0, false, nil
	case !isBook:
		return nil, 0, 0, true, errors.New("book_daily_loss and book_max_contracts need a book: book=a+b")
	case len(other) > 0:
		return nil, 0, 0, true, fmt.Errorf("a book takes only book, book_daily_loss and book_max_contracts: change %s in its strategies", strings.Join(other, " "))
	case len(names) < 2:
		return nil, 0, 0, true, errors.New("a book trades two strategies or more: book=a+b")
	case limit <= 0:
		return nil, 0, 0, true, errors.New("a book needs book_daily_loss, the loss of a day that stops every slot")
	}
	for _, n := range names {
		if _, ok := s.Strategies[n]; !ok {
			return nil, 0, 0, true, fmt.Errorf("no strategy %q saved", n)
		}
	}
	return names, limit, most, true, nil
}

// changesOf is what a try changes over the settings file, with the strategy
// it names spelled out.
func changesOf(s config.Settings, try string) string {
	if try == "current" {
		if s.Strategy == "" {
			return ""
		}
		try = "strategy=" + s.Strategy
	}
	var out []string
	for _, pair := range strings.Fields(try) {
		if names, ok := strings.CutPrefix(pair, "book="); ok {
			for _, n := range strings.Split(names, "+") {
				out = append(out, n+": "+s.Strategies[n]+";")
			}
			continue
		}
		if name, ok := strings.CutPrefix(pair, "strategy="); ok {
			out = append(out, s.Strategies[name])
			continue
		}
		out = append(out, pair)
	}
	return strings.Join(strings.Fields(strings.Join(out, " ")), " ")
}

// meanContracts is the mean of the most contracts each trade held, those it
// opened with and those added, 0 with none.
func meanContracts(trades []trade.Trade) float64 {
	if len(trades) == 0 {
		return 0
	}
	sum := 0
	for _, t := range trades {
		sum += t.MostContracts()
	}
	return float64(sum) / float64(len(trades))
}

// daily is the mean net of the days, the days without trades too, and the
// worst and the best of them.
func daily(nets []risk.Money) (mean, worst, best risk.Money) {
	if len(nets) == 0 {
		return 0, 0, 0
	}
	var sum risk.Money
	worst, best = nets[0], nets[0]
	for _, n := range nets {
		sum += n
		worst, best = min(worst, n), max(best, n)
	}
	return sum / risk.Money(len(nets)), worst, best
}

// replayAll plays a day read once with each of the settings, as many at
// once as there are cores.
func replayAll(settings []config.Settings, root, day string) ([]dayResult, error) {
	feed, err := recording.OpenReplay(root, day)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", day, err)
	}
	results := make([]dayResult, len(settings))
	// The tries play the same bars: each sign is read once for all of them.
	signs := signal.NewSigns()
	errs := make([]error, len(settings))
	slots := make(chan struct{}, runtime.NumCPU())
	var wg sync.WaitGroup
	for i, s := range settings {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i], errs[i] = replayFeed(s, day, feed.Again(), nil, signs)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("%s: %w", day, err)
	}
	return results, nil
}

// pastDays are the sessions of the last weeks before today, the oldest first,
// with the contract traded on each.
func pastDays(s config.Settings, weeks int, today time.Time) ([]recording.Day, error) {
	if weeks < 1 || weeks > 105 {
		return nil, errors.New("weeks: from 1 to 105")
	}
	sched, err := s.Schedule()
	if err != nil {
		return nil, err
	}
	closeAt, err := time.Parse("15:04", s.Session.Close)
	if err != nil {
		return nil, fmt.Errorf("session close: %w", err)
	}
	today = today.In(config.Brasilia)
	midnight := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, config.Brasilia)
	var days []recording.Day
	for at := midnight.AddDate(0, 0, -7*weeks); at.Before(midnight); at = at.AddDate(0, 0, 1) {
		noon := at.Add(12 * time.Hour)
		if !sched.TradingDay(noon) {
			continue
		}
		symbol := s.Symbol
		if symbol == "auto" {
			cfg, err := s.Engine(noon)
			if err != nil {
				return nil, err
			}
			symbol = cfg.Symbol
		}
		days = append(days, recording.Day{Date: at.Format(time.DateOnly), Symbol: symbol, Open: sched.Start(noon),
			Close: at.Add(time.Duration(closeAt.Hour())*time.Hour + time.Duration(closeAt.Minute())*time.Minute)})
	}
	return days, nil
}

// fetch records the past sessions from MetaTrader 5, for a backtest.
func fetch(path string, weeks int, stdout io.Writer) error {
	s, err := load(path)
	if err != nil {
		return err
	}
	days, err := pastDays(s, weeks, time.Now())
	if err != nil {
		return err
	}
	ctx := context.Background()
	client, err := mt5.Start(s.MT5.Python, s.MT5.Bridge, s.MT5.Terminal, false, 2*time.Minute, nil)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	if _, err := mt5.Hello(ctx, client); err != nil {
		return fmt.Errorf("MetaTrader 5: %w", err)
	}
	feed := mt5.NewFeed(client, systemClock{}, time.Duration(s.MT5.ServerOffsetMinutes)*time.Minute, 0)
	fmt.Fprintf(stdout, "Fetching %d sessions from %s to %s...\n", len(days), days[0].Date, days[len(days)-1].Date)
	report, err := recording.Fetch(ctx, feed, filepath.Join(s.DataDir, "recordings"), days, 300)
	fmt.Fprintf(stdout, "%d with their trades, %d built from minute bars, %d already recorded, %d without data.\n",
		report.Trades, report.Synthetic, report.Kept, report.Empty)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Run: winbot backtest -from %s -to %s\n", days[0].Date, days[len(days)-1].Date)
	return nil
}
