package strategy_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// spreadIdea is a bull call spread bought for 1 on the 1st with a stop at 38,
// a target at 46, a take profit at 2 and an exit by the 20th.
func spreadIdea() strategy.Idea {
	d := func(day int) time.Time { return calendar.Date(2027, 2, day) }
	return strategy.Idea{Structure: strategy.BullCallSpread, Expiry: d(26),
		Legs: strategy.Position{
			{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "ABCDB40", Strike: 40, Price: 1.5, Quantity: 1},
			{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDB44", Strike: 44, Price: 0.5, Quantity: 1},
		},
		Levels: strategy.Levels{Entry: 40, StopLower: new(38.0), TargetUpper: new(46.0)},
		Plan:   &strategy.Plan{ExitBy: d(20), TakeProfit: new(2.0)},
	}
}

func points(values ...[2]float64) []strategy.SymbolPoint {
	out := make([]strategy.SymbolPoint, len(values))
	for i, v := range values {
		out[i] = strategy.SymbolPoint{Date: calendar.Date(2027, 2, 1+i), Value: v[0], Spot: v[1]}
	}
	return out
}

func TestSimulateExits(t *testing.T) {
	entry := calendar.Date(2027, 2, 1)
	for _, tt := range []struct {
		name   string
		series []strategy.SymbolPoint
		reason strategy.BacktestExit
		day    int
		profit float64
	}{
		{"stop", points([2]float64{1, 40}, [2]float64{0.9, 39}, [2]float64{0.4, 37.5}, [2]float64{2.5, 47}), strategy.ExitStop, 3, -0.6},
		{"target", points([2]float64{1, 40}, [2]float64{1.8, 46.2}), strategy.ExitTarget, 2, 0.8},
		{"take profit", points([2]float64{1, 40}, [2]float64{2.1, 45}), strategy.ExitTakeProfit, 2, 1.1},
		{"still open", points([2]float64{1, 40}, [2]float64{1.2, 41}), strategy.ExitOpen, 2, 0.2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			run := strategy.Simulate(spreadIdea(), entry, tt.series)
			if run.Exit.Reason != tt.reason || run.Exit.Date.Day() != tt.day || !near(run.Exit.Profit, tt.profit) {
				t.Errorf("exit = %+v", run.Exit)
			}
			if len(run.Series) != tt.day {
				t.Errorf("series ends at the exit: %d points", len(run.Series))
			}
		})
	}
}

func TestSimulateExitByAndHold(t *testing.T) {
	entry := calendar.Date(2027, 2, 1)
	var series []strategy.SymbolPoint
	for day := 1; day <= 26; day++ {
		series = append(series, strategy.SymbolPoint{Date: calendar.Date(2027, 2, day), Value: 1.5, Spot: 43})
	}
	run := strategy.Simulate(spreadIdea(), entry, series)
	if run.Exit.Reason != strategy.ExitBy || run.Exit.Date.Day() != 20 || !near(run.Exit.Profit, 0.5) {
		t.Errorf("exit = %+v", run.Exit)
	}
	// Held to the expiry at 43: the 40 call is worth 3, the 44 call nothing.
	if run.Hold == nil || run.Hold.Date.Day() != 26 || !near(run.Hold.Profit, 2) {
		t.Errorf("hold = %+v", run.Hold)
	}
	// The capital is the cost of 1: half of it gained by the exit.
	if run.Capital == nil || *run.Capital != 1 || !near(run.Exit.Profit / *run.Capital, 0.5) {
		t.Errorf("capital = %v", run.Capital)
	}

	noPlan := spreadIdea()
	noPlan.Plan = nil
	if run := strategy.Simulate(noPlan, entry, series); run.Exit.Reason != strategy.ExitExpiry || !near(run.Exit.Profit, 2) {
		t.Errorf("without a plan = %+v", run.Exit)
	}
}

func TestSimulateIgnoresTheTargetsOfARange(t *testing.T) {
	idea := spreadIdea()
	idea.Plan = nil
	// An iron condor keeps its stops beyond its targets: reaching the short
	// strike is no reason to leave.
	idea.Levels = strategy.Levels{Entry: 40, StopLower: new(35.0), StopUpper: new(45.0), TargetLower: new(37.0), TargetUpper: new(43.0)}
	run := strategy.Simulate(idea, calendar.Date(2027, 2, 1), points([2]float64{1, 40}, [2]float64{1.1, 43.5}, [2]float64{0.5, 45.5}))
	if run.Exit.Reason != strategy.ExitStop || run.Exit.Date.Day() != 3 {
		t.Errorf("exit = %+v", run.Exit)
	}
}

func TestSimulateTakesOnlyTargetsBeyondTheEntry(t *testing.T) {
	idea := spreadIdea()
	idea.Plan = nil
	// A rate trade wants the price to stay above the strike of its call,
	// which is below the entry: being there already is no reason to leave.
	idea.Levels = strategy.Levels{Entry: 40, StopLower: new(30.0), TargetUpper: new(38.0)}
	run := strategy.Simulate(idea, calendar.Date(2027, 2, 1), points([2]float64{1, 40}, [2]float64{1.1, 41}))
	if run.Exit.Reason != strategy.ExitOpen {
		t.Errorf("exit = %+v", run.Exit)
	}
}

func TestTallyOfRuns(t *testing.T) {
	run := func(profit float64, capital float64, reason strategy.BacktestExit, hold *float64) strategy.Run {
		r := strategy.Run{Exit: strategy.Leaving{Settlement: strategy.Settlement{Profit: profit}, Reason: reason}}
		if capital > 0 {
			r.Capital = &capital
		}
		if hold != nil {
			r.Hold = &strategy.Settlement{Profit: *hold}
		}
		return r
	}
	got := strategy.TallyOf([]strategy.Run{
		run(1, 4, strategy.ExitTakeProfit, new(2.0)),
		run(-2, 4, strategy.ExitStop, new(-4.0)),
		run(0.5, 2, strategy.ExitBy, nil),
		run(3, 0, strategy.ExitTarget, nil), // no limit to its loss: no return
		run(9, 4, strategy.ExitOpen, nil),   // still open: left out
	})
	if got.Runs != 4 || got.Wins != 3 || got.Open != 1 || !near(got.Profit, 2.5) {
		t.Errorf("tally = %+v", got)
	}
	// Returns are of the capital: 0.25, -0.5 and 0.25.
	if got.Returns != 3 || !near(*got.AverageReturn, 0) || !near(*got.WorstReturn, -0.5) || !near(*got.BestReturn, 0.25) {
		t.Errorf("returns = %+v", got)
	}
	if got.Hold.Runs != 2 || got.Hold.Wins != 1 || !near(*got.Hold.AverageReturn, -0.25) {
		t.Errorf("hold = %+v", got.Hold)
	}
	if empty := strategy.TallyOf(nil); empty.AverageReturn != nil || empty.Hold.AverageReturn != nil {
		t.Errorf("empty = %+v", empty)
	}
}

func TestSimulateBuysBackASoldPut(t *testing.T) {
	entry := calendar.Date(2027, 2, 1)
	idea := strategy.Idea{Structure: strategy.ShortPut, Expiry: calendar.Date(2027, 3, 19),
		Legs:   strategy.Position{{Side: strategy.Sell, Instrument: strategy.Put, Ticker: "ABCDO36", Strike: 36, Price: 1, Quantity: 1}},
		Levels: strategy.Levels{Entry: 40}, Plan: &strategy.Plan{ExitBy: calendar.Date(2027, 2, 26), BuyBack: new(0.35)}}
	run := strategy.Simulate(idea, entry, points([2]float64{-1, 40}, [2]float64{-0.6, 41}, [2]float64{-0.3, 42}))
	if run.Exit.Reason != strategy.ExitTakeProfit || run.Exit.Date.Day() != 3 || !near(run.Exit.Profit, 0.7) {
		t.Errorf("exit = %+v", run.Exit)
	}
}

func TestSimulateTellsTheSpotAndEachLegAtTheExitAndAtTheExpiry(t *testing.T) {
	idea := spreadIdea()
	idea.Plan = nil
	idea.Levels = strategy.Levels{Entry: 40}
	day := func(n int) time.Time { return calendar.Date(2027, 2, n) }
	series := []strategy.SymbolPoint{
		{Date: day(1), Value: 1, Spot: 40, Legs: []float64{1.5, 0.5}},
		{Date: day(10), Value: 1.6, Spot: 42.5, Legs: []float64{2.8, 1.2}, Untraded: []bool{false, true}},
		{Date: day(26), Value: 2.6, Spot: 42.6, Legs: []float64{2.7, 0.1}},
	}
	run := strategy.Simulate(idea, day(1), series)
	if run.Entry != 40 {
		t.Errorf("entry spot = %v", run.Entry)
	}
	hold := run.Hold
	if hold == nil || hold.Spot != 42.6 || len(hold.Legs) != 2 || !near(hold.Legs[0], 2.6) || hold.Legs[1] != 0 {
		t.Fatalf("at the expiry each leg is worth its payoff on the spot: %+v", hold)
	}
	fates := run.Fates(idea.Legs)
	if len(fates) != 2 || fates[0] != strategy.Exercised || fates[1] != strategy.Worthless {
		t.Errorf("fates = %v", fates)
	}

	// Left before the expiry, each leg has the close of that session.
	idea.Plan = &strategy.Plan{ExitBy: day(10)}
	run = strategy.Simulate(idea, day(1), series)
	if run.Exit.Reason != strategy.ExitBy || run.Exit.Spot != 42.5 || len(run.Exit.Legs) != 2 || run.Exit.Legs[1] != 1.2 {
		t.Errorf("exit = %+v", run.Exit)
	}
	// The sold call had no trade on the exit: its price is an estimate.
	if u := run.Exit.Untraded; len(u) != 2 || u[0] || !u[1] {
		t.Errorf("untraded = %v", u)
	}
	if fates := run.Fates(idea.Legs); fates[0] != strategy.Exercised {
		t.Errorf("kept to the expiry, the call bought would be exercised: %v", fates)
	}
	if fates := (strategy.Run{}).Fates(idea.Legs); fates != nil {
		t.Errorf("without the expiry no fate is known: %v", fates)
	}
}

// TestSimulateHoldsARateTradeToItsExpiry: a rate trade is meant to be
// exercised. A fall to its break-even in the middle of the month neither
// closes it nor counts as a loss: only the price at the expiry does.
func TestSimulateHoldsARateTradeToItsExpiry(t *testing.T) {
	d := func(day int) time.Time { return calendar.Date(2027, 2, day) }
	for _, structure := range []strategy.Structure{strategy.RateTrade, strategy.Box} {
		idea := strategy.Idea{Structure: structure, Expiry: d(26),
			Legs: strategy.Position{
				{Side: strategy.Buy, Instrument: strategy.Stock, Ticker: "ABCD4", Price: 40, Quantity: 1},
				{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDB36", Strike: 36, Price: 4.8, Quantity: 1},
			},
			Levels: strategy.Levels{Entry: 40, StopLower: new(35.2), TargetUpper: new(36.0)},
			Plan:   &strategy.Plan{ExitBy: d(25)},
		}
		series := []strategy.SymbolPoint{
			{Date: d(1), Value: 35.2, Spot: 40, Legs: []float64{40, 4.8}},
			{Date: d(10), Value: 33.9, Spot: 34, Legs: []float64{34, 0.1}},
			{Date: d(25), Value: 36.2, Spot: 38.5, Legs: []float64{38.5, 2.3}},
			{Date: d(26), Value: 36, Spot: 38, Legs: []float64{38, 2}},
		}
		run := strategy.Simulate(idea, d(1), series)
		if run.Exit.Reason != strategy.ExitExpiry || !run.Exit.Date.Equal(d(26)) || !near(run.Exit.Profit, 0.8) {
			t.Errorf("%s: exit = %+v", structure, run.Exit)
		}
		if run.Hold == nil || run.Hold.Profit != run.Exit.Profit {
			t.Errorf("%s: hold = %+v", structure, run.Hold)
		}
	}
}

// TestSimulateCreditsTheDividendsOfTheShares: the share falls by the cash it
// pays on the ex-date, and the strikes are cut by as much. A covered call left
// before the expiry keeps the cash, and an option held to the expiry is worth
// its payoff on the cut strike.
func TestSimulateCreditsTheDividendsOfTheShares(t *testing.T) {
	d := func(day int) time.Time { return calendar.Date(2027, 2, day) }
	covered := strategy.Idea{Structure: strategy.CoveredCall, Expiry: d(26),
		Legs: strategy.Position{
			{Side: strategy.Buy, Instrument: strategy.Stock, Ticker: "ABCD4", Price: 40, Quantity: 1},
			{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDB42", Strike: 42, Price: 1, Quantity: 1},
		},
		Levels: strategy.Levels{Entry: 40},
		Plan:   &strategy.Plan{ExitBy: d(20)},
	}
	series := []strategy.SymbolPoint{
		{Date: d(1), Value: 39, Spot: 40, Legs: []float64{40, 1}},
		{Date: d(10), Value: 38.6, Spot: 39, Legs: []float64{39, 0.4}, Dividend: 1},
		{Date: d(20), Value: 39.3, Spot: 39.5, Legs: []float64{39.5, 0.2}},
		{Date: d(26), Value: 41.5, Spot: 41.5, Legs: []float64{41.5, 0}},
	}
	run := strategy.Simulate(covered, d(1), series)
	// 39.3 for the legs and 1 of dividend, against a cost of 39.
	if run.Exit.Reason != strategy.ExitBy || !near(run.Exit.Value, 40.3) || !near(run.Exit.Profit, 1.3) || !near(run.Exit.Dividends, 1) {
		t.Errorf("exit = %+v", run.Exit)
	}
	// At 41.5 the call cut to 41 is exercised for 0.5: 41.5 + 1 − 0.5.
	if h := run.Hold; h == nil || !near(h.Value, 42) || !near(h.Legs[1], 0.5) || !near(h.Dividends, 1) {
		t.Errorf("hold = %+v", run.Hold)
	}
	if fates := run.Fates(covered.Legs); fates[1] != strategy.Exercised {
		t.Errorf("fates = %v", fates)
	}

	// A dividend before the entry was not received.
	if run := strategy.Simulate(covered, d(10), series); !near(run.Exit.Dividends, 0) || !near(run.Exit.Value, 39.3) {
		t.Errorf("entered on the ex-date: %+v", run.Exit)
	}
}
