// Package swing makes ideas of swing trades with a share: where to enter,
// where to give up and where to leave, and how often the same plan worked.
package swing

import (
	"math"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
)

// Setup is what the chart did that calls for a plan.
type Setup string

// The setups: three that the decision of the chart makes, and the sequences of
// candles or of the RSI that package chart finds.
const (
	Trend            Setup = "trend"
	RangeEdge        Setup = "range_edge"
	Reversal         Setup = "reversal"
	BollingerReentry       = Setup(chart.BollingerReentry)
	RSIBreakout            = Setup(chart.RSIEarlyBreakout)
	RSIDivergence          = Setup(chart.RSIDivergence)
	FalseBreakout          = Setup(chart.FalseBreakout)
)

// Setups are all the setups.
var Setups = []Setup{Trend, RangeEdge, Reversal, BollingerReentry, RSIBreakout, RSIDivergence, FalseBreakout}

// The rules of every plan.
const (
	// EntrySessions is how many sessions after its setup an entry is valid for.
	EntrySessions = 3
	// HoldSessions is how many sessions after the entry a trade is given.
	HoldSessions = 20
	// MinReward is the least a plan may earn, in risks.
	MinReward = 1.5
	// Cost is the share of the entry that buying and selling costs in fees of
	// B3 and in worse prices. Brokerage, taxes and the rent of shares sold
	// short are apart.
	Cost = 0.001

	// openReward is the target of a plan without a level ahead, in risks.
	openReward = 2
	// maxRisk is the farthest a stop may be, in usual days (ATR).
	maxRisk = 3
	// slack is how far beyond the last swing the stop is, in usual days.
	slack = 0.25
	// clearance is how far a level must be to be a target, in usual days.
	clearance = 0.5
	// levelSessions is how far back the swings that make a level go.
	levelSessions = 120
	// touches is how often the price must have turned at a level.
	touches = 2
	tick    = 0.01
)

// extremeSessions are the ranges whose edges are levels.
var extremeSessions = []int{20, 50, 100, 200}

// Plan is a trade to make after a session.
type Plan struct {
	Setup     Setup
	Direction chart.Direction
	// Date is the session of the setup.
	Date time.Time
	// Entry is a stop order one tick beyond the session of the setup.
	Entry, Stop, Target float64
	// Projected tells a target without a level: twice the risk.
	Projected bool
}

func (p Plan) side() float64 {
	if p.Direction == chart.Bearish {
		return -1
	}
	return 1
}

func (p Plan) risk() float64 { return math.Abs(p.Entry - p.Stop) }

// RewardRisk is how many times the risk the plan earns.
func (p Plan) RewardRisk() float64 {
	if p.risk() == 0 {
		return 0
	}
	return math.Abs(p.Target-p.Entry) / p.risk()
}

// Gain and Loss are the shares of the entry that the target earns and the
// stop loses, before costs.
func (p Plan) Gain() float64 { return math.Abs(p.Target-p.Entry) / p.Entry }

// Loss is the share of the entry that the stop loses.
func (p Plan) Loss() float64 { return p.risk() / p.Entry }

func cents(price float64) float64 { return math.Round(price*100) / 100 }

// planAt makes the plan of a setup of session i, with the swings known then.
// It returns the cause when the chart allows none.
func planAt(bars []chart.Bar, pivots []chart.Pivot, i int, atr float64, setup Setup, d chart.Direction) (Plan, Cause) {
	p := Plan{Setup: setup, Direction: d, Date: bars[i].Date}
	side := p.side()
	near, swingKind := bars[i].High, chart.SwingLow
	if side < 0 {
		near, swingKind = bars[i].Low, chart.SwingHigh
	}
	p.Entry = cents(near + side*tick)
	from := max(0, i-extremeSessions[0]+1)
	var known []chart.Pivot
	for _, v := range pivots {
		// A swing is known once the sessions after it are over.
		if v.Index+chart.PivotBars > i {
			break
		}
		if v.Index <= i-levelSessions {
			continue
		}
		known = append(known, v)
		if v.Kind == swingKind {
			from = v.Index
		}
	}
	low, high := extremes(bars[from : i+1])
	p.Stop = cents(low - slack*atr)
	if side < 0 {
		p.Stop = cents(high + slack*atr)
	}
	risk := (p.Entry - p.Stop) * side
	if risk <= 0 || risk > maxRisk*atr || p.Stop <= 0 {
		return p, FarStop
	}
	target, found := level(bars[:i+1], known, p.Entry, atr, side)
	if !found {
		target, p.Projected = p.Entry+side*openReward*risk, true
	}
	p.Target = cents(target)
	// A target rounded to a cent may miss twice the risk by less than one.
	if p.Target <= 0 || p.RewardRisk() < MinReward {
		return p, LittleReward
	}
	return p, ""
}

// level is the nearest price ahead where the price turned more than once, or
// the edge of a range.
func level(bars []chart.Bar, known []chart.Pivot, entry, atr, side float64) (float64, bool) {
	best, found := 0.0, false
	try := func(price float64) {
		if away := (price - entry) * side; away >= clearance*atr && (!found || away < (best-entry)*side) {
			best, found = price, true
		}
	}
	for _, z := range chart.Zones(known, atr/2) {
		if z.Strength < touches {
			continue
		}
		if side > 0 {
			try(z.Low)
		} else {
			try(z.High)
		}
	}
	for _, n := range extremeSessions {
		if len(bars) < n {
			break
		}
		low, high := extremes(bars[len(bars)-n:])
		if side > 0 {
			try(high)
		} else {
			try(low)
		}
	}
	return best, found
}

func extremes(bars []chart.Bar) (low, high float64) {
	low, high = math.Inf(1), math.Inf(-1)
	for _, b := range bars {
		low, high = min(low, b.Low), max(high, b.High)
	}
	return low, high
}

// End is how a plan ended.
type End string

// The ends.
const (
	// Waiting for the entry, and Open after it.
	Waiting End = "waiting"
	Open    End = "open"
	Won     End = "won"
	Stopped End = "stopped"
	// TimedOut left at the close of the last session it was given.
	TimedOut End = "timed_out"
	// Expired never entered.
	Expired End = "expired"
)

// Outcome is what became of a plan.
type Outcome struct {
	End End
	// Gain is the result after Cost, in risks, once it closed.
	Gain float64
	// Sessions is how many it lasted, the one of the entry included.
	Sessions int
	// at is the session it ended in, or the last one.
	at int
}

// closed tells an outcome that counts.
func (o Outcome) closed() bool { return o.End == Won || o.End == Stopped || o.End == TimedOut }

// Play follows a plan made after session i over the later sessions. What a
// daily bar does not tell counts against the plan: the stop comes before the
// target and right after the entry, and a gap is paid.
func (p Plan) Play(bars []chart.Bar, i int) Outcome {
	side := p.side()
	// ahead and behind are the best and the worst price of a session.
	ahead := func(b chart.Bar) float64 { return max(b.High*side, b.Low*side) }
	behind := func(b chart.Bar) float64 { return min(b.High*side, b.Low*side) }
	entry, stop, target := p.Entry*side, p.Stop*side, p.Target*side
	fill, filled := 0.0, -1
	end := func(e End, price float64, j int) Outcome {
		return Outcome{End: e, Gain: (price - fill - math.Abs(fill)*Cost) / p.risk(), Sessions: j - filled + 1, at: j}
	}
	for j := i + 1; j < len(bars); j++ {
		b := bars[j]
		open := b.Open * side
		if filled < 0 {
			if j > i+EntrySessions {
				return Outcome{End: Expired, at: j - 1}
			}
			if open <= stop || open >= target {
				return Outcome{End: Expired, at: j}
			}
			if ahead(b) < entry {
				if behind(b) <= stop {
					return Outcome{End: Expired, at: j}
				}
				continue
			}
			fill, filled = max(open, entry), j
			open = fill
		}
		switch {
		case behind(b) <= stop:
			return end(Stopped, min(open, stop), j)
		case ahead(b) >= target:
			return end(Won, target, j)
		case j-filled >= HoldSessions:
			return end(TimedOut, b.Close*side, j)
		}
	}
	last := len(bars) - 1
	switch {
	case filled >= 0:
		return Outcome{End: Open, at: last}
	case last >= i+EntrySessions:
		return Outcome{End: Expired, at: last}
	}
	return Outcome{End: Waiting, at: last}
}
