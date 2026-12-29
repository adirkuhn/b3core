// Package trade follows an open position to its exit and sums up the closed
// trades.
package trade

import (
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// ExitReason tells why a position closed.
type ExitReason string

// The exits.
const (
	ExitStop      ExitReason = "stop"
	ExitTarget    ExitReason = "target"
	ExitDailyLoss ExitReason = "daily loss"
	ExitSession   ExitReason = "end of session"
	ExitManual    ExitReason = "by hand"
	ExitBroker    ExitReason = "closed in the broker"
)

// Position is an open trade.
type Position struct {
	ID       string
	Symbol   string
	Plan     risk.Plan
	OpenedAt time.Time
	// Live is true when the position is in the broker, not simulated.
	Live bool
}

// exitPrice is the price the position closes at: the bid for a long, the ask
// for a short, or the last trade when the book is empty.
func (p Position) exitPrice(t market.Tick) market.Points {
	if p.Plan.Side == signal.Long && t.Bid > 0 {
		return t.Bid
	}
	if p.Plan.Side == signal.Short && t.Ask > 0 {
		return t.Ask
	}
	return t.Last
}

// SimulatedExit tells whether a tick reaches the stop or the target. A stop
// fills slippage points worse than the price that reached it; a target is a
// limit order and fills at its price.
func (p Position) SimulatedExit(t market.Tick, slippage market.Points) (market.Points, ExitReason, bool) {
	price, sign := p.exitPrice(t), market.Points(p.Plan.Side)
	switch {
	case (price-p.Plan.Stop)*sign <= 0:
		return price - sign*slippage, ExitStop, true
	case (price-p.Plan.Target)*sign >= 0:
		return p.Plan.Target, ExitTarget, true
	}
	return 0, "", false
}

// OpenResult is the net money of the position if it closed at the tick.
func (p Position) OpenResult(t market.Tick, costPerSide risk.Money) risk.Money {
	return risk.Result(p.Plan.Side, p.Plan.Entry, p.exitPrice(t), p.Plan.Contracts, costPerSide)
}

// ExitAt is the price a market order closing the position would get.
func (p Position) ExitAt(t market.Tick) market.Points { return p.exitPrice(t) }

// Close turns the position into a closed trade.
func (p Position) Close(at time.Time, exit market.Points, reason ExitReason, costPerSide risk.Money) Trade {
	return Trade{Position: p, ClosedAt: at, Exit: exit, ExitReason: reason,
		Net: risk.Result(p.Plan.Side, p.Plan.Entry, exit, p.Plan.Contracts, costPerSide)}
}

// Trade is a closed position.
type Trade struct {
	Position
	ClosedAt   time.Time
	Exit       market.Points
	ExitReason ExitReason
	// Net is the result with costs.
	Net risk.Money
}

// Win tells whether the trade made money.
func (t Trade) Win() bool { return t.Net > 0 }
