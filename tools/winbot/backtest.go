package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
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
func backtest(path, from, to string, tries []string, saved bool, stdout io.Writer) error {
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
	variants := []string{"current"}
	settings := []config.Settings{s}
	for _, try := range tries {
		v, err := config.Apply(s, try)
		if err != nil {
			return fmt.Errorf("try %q: %w", try, err)
		}
		variants, settings = append(variants, try), append(settings, v)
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
	fmt.Fprintf(stdout, "%-*s %6s %6s %14s %6s %14s %5s\n", width, "settings", "trades", "win%", "net", "pf", "max drawdown", "days+")
	var current []trade.Trade
	var decisions []application.Decision
	perDay := map[string][]trade.Trade{}
	monthly := make([]map[string]risk.Money, len(settings))
	for i, v := range settings {
		var all []trade.Trade
		up := 0
		monthly[i] = map[string]risk.Money{}
		for _, d := range days {
			r, err := replayDay(v, d, nil)
			if err != nil {
				return fmt.Errorf("%s: %w", d, err)
			}
			all = append(all, r.trades...)
			monthly[i][d[:7]] += trade.Summarize(r.trades).Net
			if trade.Summarize(r.trades).Net > 0 {
				up++
			}
			if i == 0 {
				perDay[d] = r.trades
				decisions = append(decisions, r.decisions...)
			}
		}
		if i == 0 {
			current = all
		}
		st := trade.Summarize(all)
		fmt.Fprintf(stdout, "%-*s %6d %6.1f %14s %6.2f %14s %5d\n", width, variants[i], st.Trades, st.WinRate, st.Net, st.ProfitFactor, st.MaxDrawdown, up)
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
	fmt.Fprint(stdout, whyNot(decisions))
	fmt.Fprintln(stdout, "By day:")
	for _, d := range days {
		st := trade.Summarize(perDay[d])
		fmt.Fprintf(stdout, "  %s %3d trades %14s\n", d, st.Trades, st.Net)
	}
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

// pastDays are the sessions of the last weeks before today, the oldest first,
// with the contract traded on each.
func pastDays(s config.Settings, weeks int, today time.Time) ([]recording.Day, error) {
	if weeks < 1 || weeks > 26 {
		return nil, errors.New("weeks: from 1 to 26")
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
