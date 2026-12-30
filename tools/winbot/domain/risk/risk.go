// Package risk sizes every trade by the money it may lose and keeps the day
// within its loss. It has the last word: no sign or advice passes it.
package risk

import (
	"errors"
	"fmt"
	"math"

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
	MaxDailyLoss         Money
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
	case l.BreakevenR >= l.RewardRisk || l.TrailR >= l.RewardRisk:
		return errors.New("the stop must move before the target")
	case l.TargetPoints < 0 || l.PartialPoints < 0 || l.TargetPoints > 0 && l.TargetPoints < market.TickSize:
		return fmt.Errorf("the target and the partial in points are 0 or at least %d", market.TickSize)
	case l.PartialPoints > 0 && l.TargetPoints > 0 && l.PartialPoints >= l.TargetPoints:
		return errors.New("the partial must come before the target")
	case l.PartialPoints > 0 && (l.PartialContracts < 1 || l.PartialContracts >= l.MaxContracts):
		return errors.New("the partial closes at least one contract and keeps one")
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
	Breakeven        market.Points
	// BreakevenR and TrailR are when the stop moves, in units of the stop.
	BreakevenR, TrailR float64
}

// Shift moves the prices of the plan by the points a fill was off its entry.
func (p Plan) Shift(by market.Points) Plan {
	p.Entry, p.Stop, p.Target = p.Entry+by, p.Stop+by, p.Target+by
	if p.PartialContracts > 0 {
		p.Partial = p.Partial + by
	}
	if p.Breakeven != 0 {
		p.Breakeven += by
	}
	return p
}

// StopPoints is the distance from the entry to the stop.
func (p Plan) StopPoints() market.Points { return abs(p.Entry - p.Stop) }

// TargetPoints is the distance from the entry to the target.
func (p Plan) TargetPoints() market.Points { return abs(p.Target - p.Entry) }

// Propose sizes a trade at an entry price, with its stop from the ATR.
func Propose(l Limits, d Day, side signal.Direction, entry market.Points, atr float64) (Plan, error) {
	switch {
	case side == signal.None:
		return Plan{}, errors.New("no direction to trade")
	case d.Halted:
		return Plan{}, ErrHalted
	case d.Realized <= -l.MaxDailyLoss:
		return Plan{}, ErrDailyLoss
	case d.Trades >= l.MaxTrades:
		return Plan{}, ErrMaxTrades
	case d.ConsecutiveLosses >= l.MaxConsecutiveLosses:
		return Plan{}, ErrConsecutiveLosses
	case math.IsNaN(atr) || atr <= 0:
		return Plan{}, ErrNoVolatility
	}
	stop := market.RoundUp(market.Points(math.Ceil(atr * l.ATRMultiplier)))
	stop = min(max(stop, l.MinStop), l.MaxStop)
	costs := 2 * l.CostPerContractSide
	lossEach := Money(stop)*PointValue + costs
	// The net gain must be RewardRisk × the net loss.
	need := math.Ceil((l.RewardRisk*float64(lossEach) + float64(costs)) / float64(PointValue))
	target := market.RoundUp(market.Points(need))
	if l.TargetPoints > 0 {
		target = market.RoundUp(l.TargetPoints)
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
	return p, nil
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
