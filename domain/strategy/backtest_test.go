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
