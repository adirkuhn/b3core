package strategy

import (
	"errors"
	"math"
	"time"
)

// ErrNoLaterSessions means that no session follows the date to backtest.
var ErrNoLaterSessions = errors.New("strategy: no sessions after the date")

// BacktestExit tells why a simulated position was left.
type BacktestExit string

// The exits, in the order in which they are checked each session.
const (
	ExitStop       BacktestExit = "stop"
	ExitTarget     BacktestExit = "target"
	ExitTakeProfit BacktestExit = "take_profit"
	ExitBy         BacktestExit = "exit_by"
	ExitExpiry     BacktestExit = "expiry"
	// ExitOpen means that the stored sessions end before any exit.
	ExitOpen BacktestExit = "open"
)

// Settlement is the result of a simulated position on a session, per unit.
type Settlement struct {
	Date   time.Time
	Value  float64
	Profit float64
}

// Leaving is a settlement with its reason.
type Leaving struct {
	Settlement
	Reason BacktestExit
}

// Run is a position followed through its sessions as its plan says.
type Run struct {
	Exit Leaving
	// Hold is the result of keeping it to the expiry, and nil when the
	// stored sessions end before.
	Hold *Settlement
	// Capital is what the position ties up per unit, and nil when its loss
	// has no limit.
	Capital *float64
	// Series is the net price from the entry to the exit.
	Series []SymbolPoint
}

// Simulate follows an idea from the session after its entry on the closes
// of every session, and leaves at the first of: the stop, a target that has
// no stop beyond it, the take profit, the last session of its plan, and its
// expiry, where it is worth its payoff. Fees and slippage are left out.
func Simulate(idea Idea, entry time.Time, series []SymbolPoint) Run {
	cost := idea.Legs.Cost()
	run := Run{Capital: capitalOf(idea.Legs)}
	settle := func(p SymbolPoint, value float64) Settlement {
		return Settlement{Date: p.Date, Value: value, Profit: value - cost}
	}
	exited := false
	for _, p := range series {
		if p.Date.Before(entry) {
			continue
		}
		if !exited {
			run.Series = append(run.Series, p)
		}
		if !p.Date.After(entry) {
			continue
		}
		if !p.Date.Before(idea.Expiry) {
			s := settle(p, cost+idea.Legs.ProfitAt(p.Spot))
			run.Hold = &s
			if !exited {
				run.Exit, exited = Leaving{Settlement: s, Reason: ExitExpiry}, true
			}
			break
		}
		if exited {
			continue
		}
		if reason, ok := exitOn(idea, p); ok {
			run.Exit, exited = Leaving{Settlement: settle(p, p.Value), Reason: reason}, true
		}
	}
	if !exited && len(run.Series) > 0 {
		last := run.Series[len(run.Series)-1]
		run.Exit = Leaving{Settlement: settle(last, last.Value), Reason: ExitOpen}
	}
	return run
}

// exitOn returns the reason to leave on a session before the expiry.
func exitOn(idea Idea, p SymbolPoint) (BacktestExit, bool) {
	l := idea.Levels
	switch {
	case l.StopLower != nil && p.Spot <= *l.StopLower, l.StopUpper != nil && p.Spot >= *l.StopUpper:
		return ExitStop, true
	// A range keeps its stops beyond its targets, which are then only bounds,
	// and a target on the side of the entry is a price to stay beyond.
	case l.TargetUpper != nil && l.StopUpper == nil && *l.TargetUpper > l.Entry && p.Spot >= *l.TargetUpper,
		l.TargetLower != nil && l.StopLower == nil && *l.TargetLower < l.Entry && p.Spot <= *l.TargetLower:
		return ExitTarget, true
	}
	if idea.Plan == nil {
		return "", false
	}
	switch {
	case idea.Plan.TakeProfit != nil && p.Value >= *idea.Plan.TakeProfit:
		return ExitTakeProfit, true
	case !p.Date.Before(idea.Plan.ExitBy):
		return ExitBy, true
	}
	return "", false
}

// capitalOf is the price paid or, when more, what can be lost.
func capitalOf(p Position) *float64 {
	loss, bounded := p.MaxLoss()
	if !bounded {
		return nil
	}
	capital := math.Max(p.Cost(), loss)
	if capital <= 0 {
		return nil
	}
	return &capital
}
