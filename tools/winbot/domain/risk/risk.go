// Package risk sizes every trade by the money it may lose and keeps the day
// within its loss. It has the last word: no sign or advice passes it.
package risk

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// PointValue is what one point of the mini index is worth for one contract.
const PointValue = Money(20)

// Limits are the risk settings of the trader.
type Limits struct {
	// RiskPerTrade is the most one trade may lose at its stop, with costs.
	RiskPerTrade Money
	// MaxDailyLoss stops the day: no new trade may risk past it, and when the
	// loss of the day reaches it every position is closed.
	MaxDailyLoss Money
	// DailyTarget stops the entries of the day once the closed trades made
	// it; 0 is off.
	DailyTarget          Money
	MaxContracts         int
	MaxTrades            int
	MaxConsecutiveLosses int
	// RewardRisk is the net gain at the target per net loss at the stop.
	RewardRisk float64
	// CostPerContractSide is the brokerage and fees of one contract each way.
	CostPerContractSide Money
	// The stop is ATRMultiplier × the ATR of the stop frame, between MinStop
	// and MaxStop points.
	ATRMultiplier    float64
	MinStop, MaxStop market.Points
	// PartialContracts close when the trade nets PartialR × its risk, and the
	// stop of the rest moves to the entry with its costs. A PartialR of 0, or
	// too few contracts to keep one, trades without a partial.
	PartialR         float64
	PartialContracts int
	// The stop moves to the entry with its costs once the trade went
	// BreakevenR × its stop in favour, and follows the best price a stop
	// behind once it went TrailR × its stop. 0 turns each off.
	BreakevenR, TrailR float64
	// TargetPoints and PartialPoints, when above 0, place the target and the
	// partial at those points from the entry instead of by their reward.
	TargetPoints, PartialPoints market.Points
	// TargetAtLevel aims at the next level of the day in the way of the
	// trade, refusing it when that level is short of RewardRisk; with no
	// level in the way the target is by RewardRisk. StopAtLevel places the
	// stop a tick behind the first candle, between MinStop and MaxStop.
	TargetAtLevel, StopAtLevel bool
	// StopOffset is how many points further than a tick behind its level
	// the stop of StopAtLevel is.
	StopOffset market.Points
	// RoomToLevel refuses a trade with a level of the day in its way short
	// of its target, a resistance over a long or a support under a short,
	// keeping the target by RewardRisk.
	RoomToLevel bool
	// Ladder aims one contract at RewardRisk, one at the next level of the
	// day past it and the rest at the level after that, a level missing
	// taken one stop further. The stop of the rest moves to the entry with
	// its costs at the first, and to the first at the second.
	Ladder bool
	// NoTarget places no target: the trade exits at its stop, as it moves,
	// or at the end of the session.
	NoTarget bool
}

// Levels are the prices of the day a plan may aim at, and the stops behind
// the first candle: under its low for a long, over its high for a short.
// Zero is unknown.
type Levels struct {
	Prices              []market.Points
	StopLong, StopShort market.Points
}

// Validate refuses limits that would not hold the risk.
func (l Limits) Validate() error {
	switch {
	case l.RiskPerTrade <= 0:
		return errors.New("risk per trade must be positive")
	case l.MaxDailyLoss < l.RiskPerTrade:
		return errors.New("max daily loss must be at least the risk per trade")
	case l.MaxContracts < 1:
		return errors.New("max contracts must be at least 1")
	case l.MaxTrades < 1:
		return errors.New("max trades must be at least 1")
	case l.MaxConsecutiveLosses < 1:
		return errors.New("max consecutive losses must be at least 1")
	case l.DailyTarget < 0:
		return errors.New("the daily target is 0 or more")
	case l.RewardRisk < 1:
		return errors.New("reward to risk must be at least 1")
	case l.CostPerContractSide < 0:
		return errors.New("cost per contract cannot be negative")
	case l.ATRMultiplier <= 0:
		return errors.New("ATR multiplier must be positive")
	case l.MinStop < market.TickSize:
		return fmt.Errorf("minimum stop must be at least %d points", market.TickSize)
	case l.MaxStop < l.MinStop:
		return errors.New("maximum stop must be at least the minimum stop")
	case l.PartialR < 0 || l.PartialContracts < 0:
		return errors.New("the partial cannot be negative")
	case l.PartialR > 0 && l.PartialR >= l.RewardRisk:
		return errors.New("the partial must come before the target")
	case l.BreakevenR < 0 || l.TrailR < 0:
		return errors.New("the moves of the stop cannot be negative")
	case l.NoTarget && (l.Ladder || l.TargetPoints > 0 || l.TargetAtLevel || l.RoomToLevel):
		return errors.New("a trade without a target takes no ladder, target in points or target at a level")
	case !l.NoTarget && (l.BreakevenR >= l.RewardRisk || l.TrailR >= l.RewardRisk):
		return errors.New("the stop must move before the target")
	case l.TargetPoints < 0 || l.PartialPoints < 0 || l.TargetPoints > 0 && l.TargetPoints < market.TickSize:
		return fmt.Errorf("the target and the partial in points are 0 or at least %d", market.TickSize)
	case l.PartialPoints > 0 && l.TargetPoints > 0 && l.PartialPoints >= l.TargetPoints:
		return errors.New("the partial must come before the target")
	case l.PartialPoints > 0 && (l.PartialContracts < 1 || l.PartialContracts >= l.MaxContracts):
		return errors.New("the partial closes at least one contract and keeps one")
	case l.StopOffset < 0:
		return errors.New("the stop offset must not be negative")
	case l.Ladder && (l.PartialR > 0 || l.PartialPoints > 0 || l.TargetPoints > 0 || l.TargetAtLevel):
		return errors.New("a ladder of targets takes no partial, target in points or target at a level")
	case l.PartialR > 0 && (l.PartialContracts < 1 || l.PartialContracts >= l.MaxContracts):
		return errors.New("the partial closes at least one contract and keeps one")
	}
	return nil
}

// Day is the trading of the day so far.
type Day struct {
	// Realized is the net result of the closed trades, with costs.
	Realized          Money
	Trades            int
	ConsecutiveLosses int
	// Halted is set when the day stopped: by the daily loss or by hand.
	Halted bool
}

// Record adds the net result of a closed trade.
func (d Day) Record(net Money) Day {
	d.Realized += net
	d.Trades++
	if net < 0 {
		d.ConsecutiveLosses++
	} else {
		d.ConsecutiveLosses = 0
	}
	return d
}

// The reasons a trade is refused.
var (
	ErrHalted            = errors.New("the day is halted")
	ErrDailyLoss         = errors.New("the daily loss is used up")
	ErrMaxTrades         = errors.New("the most trades of the day were made")
	ErrConsecutiveLosses = errors.New("too many losses in a row")
	ErrTooSmall          = errors.New("the risk allowed does not pay for one contract")
	ErrNoVolatility      = errors.New("no ATR to place the stop")
	ErrTargetTooClose    = errors.New("the next level is short of the reward")
	ErrDailyTarget       = errors.New("the day made its target")
)

// Plan is a trade ready to be sent: its stop and target are part of it.
type Plan struct {
	Side      signal.Direction
	Entry     market.Points
	Stop      market.Points
	Target    market.Points
	Contracts int
	// Risk is the net loss at the stop and Reward the net gain at the target,
	// with the partial when there is one.
	Risk, Reward Money
	// PartialContracts close at Partial, and then the stop of the rest moves
	// to Breakeven, the entry with its costs. None when PartialContracts is 0.
	Partial          market.Points
	PartialContracts int
	// Partial2Contracts close at Partial2 after the first, and then the stop
	// of the rest moves to Partial. None when Partial2Contracts is 0.
	Partial2          market.Points
	Partial2Contracts int
	Breakeven         market.Points
	// BreakevenR and TrailR are when the stop moves, in units of the stop.
	BreakevenR, TrailR float64
}

// Shift moves the prices of the plan by the points a fill was off its entry.
func (p Plan) Shift(by market.Points) Plan {
	p.Entry, p.Stop = p.Entry+by, p.Stop+by
	if p.Target != 0 {
		p.Target += by
	}
	if p.PartialContracts > 0 {
		p.Partial = p.Partial + by
	}
	if p.Partial2Contracts > 0 {
		p.Partial2 += by
	}
	if p.Breakeven != 0 {
		p.Breakeven += by
	}
	return p
}

// StopPoints is the distance from the entry to the stop.
func (p Plan) StopPoints() market.Points { return abs(p.Entry - p.Stop) }

// TargetPoints is the distance from the entry to the target, 0 when there
// is none.
func (p Plan) TargetPoints() market.Points {
	if p.Target == 0 {
		return 0
	}
	return abs(p.Target - p.Entry)
}

// Propose sizes a trade at an entry price, with its stop from the ATR.
func Propose(l Limits, d Day, side signal.Direction, entry market.Points, atr float64) (Plan, error) {
	return ProposeAt(l, d, side, entry, atr, Levels{})
}

// ProposeAt sizes a trade with the levels of the day, as the limits use them.
func ProposeAt(l Limits, d Day, side signal.Direction, entry market.Points, atr float64, lv Levels) (Plan, error) {
	switch {
	case side == signal.None:
		return Plan{}, errors.New("no direction to trade")
	case d.Halted:
		return Plan{}, ErrHalted
	case d.Realized <= -l.MaxDailyLoss:
		return Plan{}, ErrDailyLoss
	case l.DailyTarget > 0 && d.Realized >= l.DailyTarget:
		return Plan{}, ErrDailyTarget
	case d.Trades >= l.MaxTrades:
		return Plan{}, ErrMaxTrades
	case d.ConsecutiveLosses >= l.MaxConsecutiveLosses:
		return Plan{}, ErrConsecutiveLosses
	case math.IsNaN(atr) || atr <= 0:
		return Plan{}, ErrNoVolatility
	}
	stop := market.RoundUp(market.Points(math.Ceil(atr * l.ATRMultiplier)))
	if behind := lv.stopBehind(side, entry); l.StopAtLevel && behind > 0 {
		stop = behind + l.StopOffset
	}
	stop = min(max(stop, l.MinStop), l.MaxStop)
	costs := 2 * l.CostPerContractSide
	lossEach := Money(stop)*PointValue + costs
	// The net gain must be RewardRisk × the net loss.
	need := math.Ceil((l.RewardRisk*float64(lossEach) + float64(costs)) / float64(PointValue))
	target := market.RoundUp(market.Points(need))
	if l.TargetPoints > 0 {
		target = market.RoundUp(l.TargetPoints)
	}
	if next := lv.next(side, entry); l.TargetAtLevel && next > 0 {
		if next < target {
			return Plan{}, ErrTargetTooClose
		}
		target = next
	}
	if next := lv.next(side, entry); l.RoomToLevel && next > 0 && next < target {
		return Plan{}, ErrTargetTooClose
	}

	allowed := min(l.RiskPerTrade, l.MaxDailyLoss+d.Realized)
	contracts := min(int(allowed/lossEach), l.MaxContracts)
	if contracts < 1 {
		return Plan{}, ErrTooSmall
	}
	sign := market.Points(side)
	gainEach := Money(target)*PointValue - costs
	p := Plan{
		Side:      side,
		Entry:     entry,
		Stop:      entry - sign*stop,
		Target:    entry + sign*target,
		Contracts: contracts,
		Risk:      lossEach * Money(contracts),
		Reward:    gainEach * Money(contracts),
	}
	if l.NoTarget {
		p.Target, p.Reward = 0, 0
	}
	even := entry + sign*market.RoundUp(market.Points(math.Ceil(float64(costs)/float64(PointValue))))
	if l.BreakevenR > 0 || l.TrailR > 0 {
		p.Breakeven, p.BreakevenR, p.TrailR = even, l.BreakevenR, l.TrailR
	}
	if (l.PartialR > 0 || l.PartialPoints > 0) && contracts > l.PartialContracts {
		partial := market.RoundUp(market.Points(math.Ceil((l.PartialR*float64(lossEach) + float64(costs)) / float64(PointValue))))
		if l.PartialPoints > 0 {
			partial = market.RoundUp(l.PartialPoints)
		}
		p.Partial, p.PartialContracts, p.Breakeven = entry+sign*partial, l.PartialContracts, even
		p.Reward = (Money(partial)*PointValue-costs)*Money(l.PartialContracts) + gainEach*Money(contracts-l.PartialContracts)
	}
	if l.Ladder {
		p = p.ladder(lv.beyond(side, entry, target), target, stop, even, costs)
	}
	return p, nil
}

// ladder spreads the contracts of a plan over its target and the two levels
// past it, one stop apart when a level is missing.
func (p Plan) ladder(levels []market.Points, first, stop, even market.Points, costs Money) Plan {
	targets := []market.Points{first}
	for i := 0; len(targets) < 3; i++ {
		next := targets[len(targets)-1] + stop
		if i < len(levels) {
			next = levels[i]
		}
		targets = append(targets, next)
	}
	sign := market.Points(p.Side)
	gain := func(points market.Points, n int) Money { return (Money(points)*PointValue - costs) * Money(n) }
	switch {
	case p.Contracts >= 3:
		p.Partial, p.PartialContracts = p.Entry+sign*targets[0], 1
		p.Partial2, p.Partial2Contracts = p.Entry+sign*targets[1], 1
		p.Target = p.Entry + sign*targets[2]
		p.Reward = gain(targets[0], 1) + gain(targets[1], 1) + gain(targets[2], p.Contracts-2)
	case p.Contracts == 2:
		p.Partial, p.PartialContracts = p.Entry+sign*targets[0], 1
		p.Target = p.Entry + sign*targets[1]
		p.Reward = gain(targets[0], 1) + gain(targets[1], 1)
	default:
		return p
	}
	p.Breakeven = even
	return p
}

// beyond is the points from the entry to the levels in the way of the trade
// past a distance, the nearest first.
func (lv Levels) beyond(side signal.Direction, entry, past market.Points) []market.Points {
	var out []market.Points
	for _, p := range lv.Prices {
		if d := (p - entry) * market.Points(side); d > past {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out
}

// stopBehind is the points from the entry to a tick behind the first
// candle, or 0 when it is not behind the entry.
func (lv Levels) stopBehind(side signal.Direction, entry market.Points) market.Points {
	switch {
	case side == signal.Long && lv.StopLong > 0 && lv.StopLong < entry:
		return entry - lv.StopLong + market.TickSize
	case side == signal.Short && lv.StopShort > entry:
		return lv.StopShort - entry + market.TickSize
	}
	return 0
}

// next is the points from the entry to the nearest level in the way of the
// trade, or 0 when there is none.
func (lv Levels) next(side signal.Direction, entry market.Points) market.Points {
	var best market.Points
	for _, p := range lv.Prices {
		if d := (p - entry) * market.Points(side); d > 0 && (best == 0 || d < best) {
			best = d
		}
	}
	return best
}

// DailyLossHit tells whether the closed trades and the open one together
// lost the daily limit.
func DailyLossHit(l Limits, d Day, open Money) bool {
	return d.Realized+open <= -l.MaxDailyLoss
}

// Result is the net money of a trade closed at a price.
func Result(side signal.Direction, entry, exit market.Points, contracts int, costPerSide Money) Money {
	points := (exit - entry) * market.Points(side)
	return (Money(points)*PointValue - 2*costPerSide) * Money(contracts)
}

func abs(p market.Points) market.Points {
	if p < 0 {
		return -p
	}
	return p
}
