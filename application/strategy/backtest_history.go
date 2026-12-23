package strategy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// The history is entered once a week, so that the runs overlap less, and
// in at most maxHistoryEntries sessions spread over all of it.
const (
	historyStep       = 5
	maxHistoryEntries = 250
	historyWorkers    = 4
)

// HistoryData also lists the sessions of an asset's options.
type HistoryData interface {
	BacktestData
	OptionSessions(ctx context.Context, ticker string) ([]time.Time, error)
}

// HistoryInput names the asset and the structure.
type HistoryInput struct {
	User      identity.Identity
	Ticker    string
	Structure strategy.Structure
}

// Entry is a session of the history and the ideas of the structure on it.
type Entry struct {
	Date  time.Time
	Ideas []Tested
}

// History is how a structure would have done on an asset with today's rules,
// entered every Step sessions over the stored options.
type History struct {
	Ticker    string
	Structure strategy.Structure
	// From and To are the first and last sessions with options, nil when
	// there are none.
	From, To *time.Time
	Step     int
	// Sessions is how many sessions were analysed.
	Sessions int
	Entries  []Entry
	Tally    strategy.Tally
}

// BacktestHistory reruns the engine over the history of an asset. It saves
// nothing.
type BacktestHistory struct {
	backtest *Backtest
	market   HistoryData
}

// NewBacktestHistory wires the use case.
func NewBacktestHistory(transactor application.Transactor, analyser Analyser, market HistoryData, settings settings.Repository,
	clock application.Clock, ratings Ratings) *BacktestHistory {
	return &BacktestHistory{NewBacktest(transactor, analyser, market, settings, clock, ratings), market}
}

// Execute runs the sessions in a few workers and returns them oldest first.
func (uc *BacktestHistory) Execute(ctx context.Context, input HistoryInput) (History, error) {
	result := History{Ticker: input.Ticker, Structure: input.Structure}
	today := calendar.Today(uc.backtest.clock.Now())
	var dates []time.Time
	err := uc.backtest.transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) error {
		var err error
		dates, err = uc.market.OptionSessions(ctx, input.Ticker)
		return err
	})
	if err != nil {
		return History{}, fmt.Errorf("backtest history: sessions: %w", err)
	}
	dates = slices.DeleteFunc(dates, func(d time.Time) bool { return !d.Before(today) })
	if len(dates) == 0 {
		return result, nil
	}
	result.From, result.To = &dates[0], &dates[len(dates)-1]
	rules, err := rulesOf(ctx, uc.backtest.transactor, uc.backtest.settings)
	if err != nil {
		return History{}, err
	}
	// A structure asked for by name is run even while it is off.
	rules.Premium = true
	quality, err := qualityOf(ctx, uc.backtest.ratings, input.User, input.Ticker)
	if err != nil {
		return History{}, err
	}
	// The last session has none after it to follow.
	result.Step = max(historyStep, (len(dates)-1+maxHistoryEntries-1)/maxHistoryEntries)
	var entries []time.Time
	for i := len(dates) - 1 - result.Step; i >= 0; i -= result.Step {
		entries = append(entries, dates[i])
	}
	result.Sessions = len(entries)
	found := make([]Entry, len(entries))
	keep := func(s strategy.Structure) bool { return s == input.Structure }
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		first  error
		next   = make(chan int)
		worker = func() {
			defer wg.Done()
			for i := range next {
				tested, err := uc.entry(ctx, input, entries[i], rules, quality, keep)
				if err != nil {
					mu.Lock()
					if first == nil {
						first = err
						cancel()
					}
					mu.Unlock()
					continue
				}
				found[i] = tested
			}
		}
	)
	for range historyWorkers {
		wg.Add(1)
		go worker()
	}
	for i := range entries {
		select {
		case next <- i:
		case <-ctx.Done():
		}
	}
	close(next)
	wg.Wait()
	if first != nil {
		return History{}, first
	}
	var runs []strategy.Run
	for i := len(found) - 1; i >= 0; i-- {
		if len(found[i].Ideas) == 0 {
			continue
		}
		result.Entries = append(result.Entries, found[i])
		for _, t := range found[i].Ideas {
			runs = append(runs, t.Run)
		}
	}
	result.Tally = strategy.TallyOf(runs)
	return result, nil
}

// entry tests one session. One with nothing after it to follow has no ideas.
// It runs in a worker, beyond the recovery of the request, so a panic of the
// engine becomes its error instead of ending the process.
func (uc *BacktestHistory) entry(ctx context.Context, input HistoryInput, date time.Time, rules strategy.Rules,
	quality *strategy.Quality, keep func(strategy.Structure) bool) (found Entry, err error) {
	defer func() {
		if p := recover(); p != nil {
			found, err = Entry{}, fmt.Errorf("backtest history: %s: %v", date.Format(time.DateOnly), p)
		}
	}()
	analysis, err := uc.backtest.analyser.Execute(ctx, input.Ticker, date)
	if err != nil {
		return Entry{}, err
	}
	tested, err := uc.backtest.testOn(ctx, input.User, analysis, rules, quality, keep)
	if errors.Is(err, strategy.ErrNoLaterSessions) {
		return Entry{Date: date}, nil
	}
	return Entry{Date: analysis.Date, Ideas: tested.Ideas}, err
}
