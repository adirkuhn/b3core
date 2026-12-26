package strategy

import (
	"errors"
	"math"
	"slices"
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
	// Spot is the close of the asset, and Legs the price of each leg: its
	// close before the expiry, its payoff on the spot at the expiry.
	Spot float64
	Legs []float64
	// Untraded tells the option legs without a trade in that session, whose
	// price is an estimate. None at the expiry, where each leg is its payoff.
	Untraded []bool
	// Dividends is the cash the shares of the position received since the
	// entry, per unit, already in the value.
	Dividends float64
}

// Leaving is a settlement with its reason.
type Leaving struct {
	Settlement
	Reason BacktestExit
}

// Run is a position followed through its sessions as its plan says.
type Run struct {
	// Entry is the close of the asset on the session of the entry.
	Entry float64
	Exit  Leaving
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
// expiry, where it is worth its payoff. A structure held to its expiry
// leaves only there. The shares keep the dividends of the ex-dates after the
// entry, and the options are worth their payoff on the strikes cut by them.
// Fees and slippage are left out.
func Simulate(idea Idea, entry time.Time, series []SymbolPoint) Run {
	cost := idea.Legs.Cost()
	shares := idea.Legs.shares()
	run := Run{Capital: capitalOf(idea.Legs)}
	paid := 0.0 // the dividends per share since the entry
	settle := func(p SymbolPoint, value float64, legs []float64) Settlement {
		received := shares * paid
		value += received
		return Settlement{Date: p.Date, Value: value, Profit: value - cost, Spot: p.Spot, Legs: legs, Dividends: received}
	}
	quoted := func(p SymbolPoint) Settlement {
		s := settle(p, p.Value, p.Legs)
		s.Untraded = p.Untraded
		return s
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
			run.Entry = p.Spot
			continue
		}
		paid += p.Dividend
		if !p.Date.Before(idea.Expiry) {
			cut := idea.Legs.cut(paid)
			s := settle(p, cost+cut.ProfitAt(p.Spot), payoffs(cut, p.Spot))
			run.Hold = &s
			if !exited {
				run.Exit, exited = Leaving{Settlement: s, Reason: ExitExpiry}, true
			}
			break
		}
		if exited {
			continue
		}
		marked := p
		marked.Value += shares * paid
		if reason, ok := exitOn(idea, marked); ok {
			run.Exit, exited = Leaving{Settlement: quoted(p), Reason: reason}, true
		}
	}
	if !exited && len(run.Series) > 0 {
		last := run.Series[len(run.Series)-1]
		run.Exit = Leaving{Settlement: quoted(last), Reason: ExitOpen}
	}
	return run
}

// shares are the units of the asset held, negative when sold short.
func (p Position) shares() float64 {
	var n float64
	for _, l := range p {
		if l.Instrument == Stock {
			n += l.sign()
		}
	}
	return n
}

// cut is the position with the strikes of its options lowered by the
// dividends paid, as the exchange does on each ex-date.
func (p Position) cut(dividends float64) Position {
	if dividends == 0 {
		return p
	}
	out := slices.Clone(p)
	for i := range out {
		if out[i].Instrument != Stock {
			out[i].Strike -= dividends
		}
	}
	return out
}

// payoffs are the prices of the legs at the expiry on a spot.
func payoffs(p Position, spot float64) []float64 {
	out := make([]float64, len(p))
	for i, l := range p {
		out[i] = l.valueAt(spot)
	}
	return out
}

// Fate is how a leg ends at the expiry.
type Fate string

const (
	// Exercised ends in the money: worth its intrinsic value.
	Exercised Fate = "exercised"
	// Worthless ends out of the money ("virou pó").
	Worthless Fate = "worthless"
	// FateShare is the asset itself, and FateLater an option of a later expiry.
	FateShare Fate = "share"
	FateLater Fate = "later"
)

// Fates tell how each leg ends at the expiry, whether or not the plan left
// before it; nil when the stored sessions end before the expiry.
func (r Run) Fates(p Position) []Fate {
	if r.Hold == nil || len(r.Hold.Legs) != len(p) {
		return nil
	}
	out := make([]Fate, len(p))
	for i, l := range p {
		switch {
		case l.Instrument == Stock:
			out[i] = FateShare
		case l.Later != nil:
			out[i] = FateLater
		case r.Hold.Legs[i] > 0:
			out[i] = Exercised
		default:
			out[i] = Worthless
		}
	}
	return out
}

// HeldToExpiry tells the structures meant to be exercised: a rate trade and
// a box earn their rate only at the expiry. A fall in the middle of the
// month does not close them, and the price before it is no result.
func (s Structure) HeldToExpiry() bool { return s == RateTrade || s == Box }

// exitOn returns the reason to leave on a session before the expiry.
func exitOn(idea Idea, p SymbolPoint) (BacktestExit, bool) {
	if idea.Structure.HeldToExpiry() {
		return "", false
	}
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
	case idea.Plan.TakeProfit != nil && p.Value >= *idea.Plan.TakeProfit,
		idea.Plan.BuyBack != nil && -p.Value <= *idea.Plan.BuyBack:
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

// Tally sums the runs of many sessions. Runs still open when the stored
// sessions end are only counted in Open.
type Tally struct {
	Runs, Wins, Open int
	// Profit is the sum of the profits per unit.
	Profit float64
	// Returns counts the runs with a capital, whose profit over it gives the
	// returns: one whose loss has no limit has none.
	Returns                                int
	AverageReturn, WorstReturn, BestReturn *float64
	// Hold is the same for the runs kept to their expiry.
	Hold HoldTally
}

// HoldTally sums the runs kept to their expiry.
type HoldTally struct {
	Runs, Wins    int
	AverageReturn *float64
}

// TallyOf sums runs.
func TallyOf(runs []Run) Tally {
	var t Tally
	var sum, holdSum float64
	holdReturns := 0
	for _, r := range runs {
		if r.Hold != nil {
			t.Hold.Runs++
			if r.Hold.Profit > 0 {
				t.Hold.Wins++
			}
			if r.Capital != nil {
				holdSum += r.Hold.Profit / *r.Capital
				holdReturns++
			}
		}
		if r.Exit.Reason == ExitOpen {
			t.Open++
			continue
		}
		t.Runs++
		t.Profit += r.Exit.Profit
		if r.Exit.Profit > 0 {
			t.Wins++
		}
		if r.Capital == nil {
			continue
		}
		ret := r.Exit.Profit / *r.Capital
		sum += ret
		t.Returns++
		if t.WorstReturn == nil || ret < *t.WorstReturn {
			t.WorstReturn = new(ret)
		}
		if t.BestReturn == nil || ret > *t.BestReturn {
			t.BestReturn = new(ret)
		}
	}
	if t.Returns > 0 {
		t.AverageReturn = new(sum / float64(t.Returns))
	}
	if holdReturns > 0 {
		t.Hold.AverageReturn = new(holdSum / float64(holdReturns))
	}
	return t
}
