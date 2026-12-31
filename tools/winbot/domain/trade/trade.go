// Package trade follows an open position to its exit and sums up the closed
// trades.
package trade

import (
	"slices"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/advice"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// ExitReason tells why a position closed.
type ExitReason string

// The exits.
const (
	ExitStop      ExitReason = "stop"
	ExitBreakeven ExitReason = "breakeven" // the stop moved to the entry
	ExitTrail     ExitReason = "trailing stop"
	ExitTarget    ExitReason = "target"
	ExitDailyLoss ExitReason = "daily loss"
	ExitSession   ExitReason = "end of session"
	ExitTime      ExitReason = "held its bars"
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
	// MaxFavorable and MaxAdverse are the most points the position went in
	// its favour and against it while open.
	MaxFavorable, MaxAdverse market.Points
	// Context is why the bot entered.
	Context *Context
	// Taken is the contracts the partial closed, at PartialExit and
	// PartialAt, for Banked net.
	Taken       int
	PartialExit market.Points
	PartialAt   time.Time
	Banked      risk.Money
	// Steps is the partials taken: 1 after the first, 2 after the second.
	Steps int
	// StopSent is the stop the broker holds.
	StopSent market.Points
	// Trailed is the stop behind the bars closed since the entry, 0 until
	// there are enough of them.
	Trailed market.Points
	// Adds are the contracts added one each past the entry in favour, the
	// oldest first. They share the stop of the position.
	Adds []Added
}

// Added is a contract added to a position: its price and when it filled.
type Added struct {
	Price market.Points
	At    time.Time
}

// MostContracts is the most contracts the position held: those of the plan
// and those added.
func (p Position) MostContracts() int { return p.Plan.Contracts + len(p.Adds) }

// Contracts is how many contracts are still open.
func (p Position) Contracts() int { return p.Plan.Contracts - p.Taken + len(p.Adds) }

// AddDue tells whether a tick went stepR times the risk of the plan in
// favour past the last fill, the entry or the last add.
func (p Position) AddDue(t market.Tick, stepR float64) bool {
	price := p.exitPrice(t)
	if price == 0 || stepR <= 0 {
		return false
	}
	last := p.Plan.Entry
	if n := len(p.Adds); n > 0 {
		last = p.Adds[n-1].Price
	}
	return float64((price-last)*market.Points(p.Plan.Side)) >= stepR*float64(p.Plan.StopPoints())
}

// Add is the position with one more contract, filled at a price and time.
func (p Position) Add(price market.Points, at time.Time) Position {
	p.Adds = append(slices.Clone(p.Adds), Added{Price: price, At: at})
	return p
}

// LossAtStop is the money the open contracts, and one more added at add
// when it is not 0, would lose at the stop; 0 when the stop is in profit.
// The partials banked are not counted.
func (p Position) LossAtStop(add market.Points, costPerSide risk.Money) risk.Money {
	at := p.Stop()
	result := p.result(at, costPerSide)
	if add != 0 {
		result += risk.Result(p.Plan.Side, add, at, 1, costPerSide)
	}
	return max(0, -result)
}

// result is the net money of the open contracts closed at a price, without
// the partials banked.
func (p Position) result(exit market.Points, costPerSide risk.Money) risk.Money {
	net := risk.Result(p.Plan.Side, p.Plan.Entry, exit, p.Plan.Contracts-p.Taken, costPerSide)
	for _, a := range p.Adds {
		net += risk.Result(p.Plan.Side, a.Price, exit, 1, costPerSide)
	}
	return net
}

// Stop is where the open contracts stop: the first stop, the breakeven once
// the partial is taken or the trade went BreakevenR in favour, or a stop
// behind the best price once it went TrailR, whichever is the closest.
func (p Position) Stop() market.Points {
	stop, _ := p.stop()
	return stop
}

func (p Position) stop() (market.Points, ExitReason) {
	sign := market.Points(p.Plan.Side)
	stop, why := p.Plan.Stop, ExitStop
	tighter := func(s market.Points, r ExitReason) {
		if (s-stop)*sign > 0 {
			stop, why = s, r
		}
	}
	risked := float64(p.Plan.StopPoints())
	if p.Taken > 0 || p.Plan.BreakevenR > 0 && float64(p.MaxFavorable) >= p.Plan.BreakevenR*risked {
		tighter(p.Plan.Breakeven, ExitBreakeven)
	}
	if p.Steps >= 2 {
		tighter(p.Plan.Partial, ExitBreakeven)
	}
	if p.Plan.TrailR > 0 && float64(p.MaxFavorable) >= p.Plan.TrailR*risked {
		tighter(p.Plan.Entry+sign*(p.MaxFavorable-p.Plan.StopPoints()), ExitTrail)
	}
	if p.Trailed != 0 {
		tighter(p.Trailed, ExitTrail)
	}
	return stop, why
}

// TrailBy moves the stop behind the last n bars closed since the entry,
// offset points under their lowest low for a long and over their highest
// high for a short. Bars that started before the entry are not read, and the
// stop never moves back.
func (p Position) TrailBy(bars []market.Bar, n int, offset market.Points) Position {
	if n < 1 {
		return p
	}
	var after []market.Bar
	for _, b := range bars {
		if !b.Start.Before(p.OpenedAt) {
			after = append(after, b)
		}
	}
	if len(after) < n {
		return p
	}
	last := after[len(after)-n:]
	level := last[0].Low - offset
	if p.Plan.Side == signal.Short {
		level = last[0].High + offset
	}
	for _, b := range last[1:] {
		if p.Plan.Side == signal.Short {
			level = max(level, b.High+offset)
		} else {
			level = min(level, b.Low-offset)
		}
	}
	if p.Trailed == 0 || (level-p.Trailed)*market.Points(p.Plan.Side) > 0 {
		p.Trailed = level
	}
	return p
}

// NextPartial is the price and contracts of the partial not taken yet, and
// the stop of the rest after it; no contracts when there is none left.
func (p Position) NextPartial() (at market.Points, contracts int, stop market.Points) {
	switch {
	case p.Steps == 0 && p.Plan.PartialContracts > 0:
		return p.Plan.Partial, p.Plan.PartialContracts, p.Plan.Breakeven
	case p.Steps == 1 && p.Plan.Partial2Contracts > 0:
		return p.Plan.Partial2, p.Plan.Partial2Contracts, p.Plan.Partial
	}
	return 0, 0, 0
}

// PartialDue tells whether a tick reaches the partial not taken yet.
func (p Position) PartialDue(t market.Tick) bool {
	at, contracts, _ := p.NextPartial()
	if contracts <= 0 {
		return false
	}
	price := p.exitPrice(t)
	return price > 0 && (price-at)*market.Points(p.Plan.Side) >= 0
}

// TakePartial closes the contracts of the next partial at a price.
func (p Position) TakePartial(at time.Time, exit market.Points, costPerSide risk.Money) Position {
	_, contracts, _ := p.NextPartial()
	if p.Steps == 0 {
		p.PartialExit, p.PartialAt = exit, at
	}
	p.Steps++
	p.Taken += contracts
	p.Banked += risk.Result(p.Plan.Side, p.Plan.Entry, exit, contracts, costPerSide)
	return p
}

// Context is the decision to enter: what every sign read, how volatile the
// market was and what the advisor answered.
type Context struct {
	// Why sums up the decision in one line.
	Why   string
	Votes []signal.Vote
	Score int
	// ATR is of the stop frame; StopPoints the distance to the stop.
	ATR, StopPoints market.Points
	Advice          *advice.Advice
}

// Track notes how far a tick takes the position in its favour and against it.
func (p Position) Track(t market.Tick) Position {
	price := p.exitPrice(t)
	if price == 0 {
		return p
	}
	move := (price - p.Plan.Entry) * market.Points(p.Plan.Side)
	p.MaxFavorable = max(p.MaxFavorable, move)
	p.MaxAdverse = max(p.MaxAdverse, -move)
	return p
}

// exitPrice is the price the position closes at: the bid for a long, the ask
// for a short, or the last trade when the book is empty.
func (p Position) exitPrice(t market.Tick) market.Points {
	switch p.Plan.Side {
	case signal.Long:
		return t.SellPrice()
	case signal.Short:
		return t.BuyPrice()
	}
	return t.Last
}

// SimulatedExit tells whether a tick reaches the stop or the target. A stop
// fills slippage points worse than the price that reached it; a target is a
// limit order and fills at its price.
func (p Position) SimulatedExit(t market.Tick, slippage market.Points) (market.Points, ExitReason, bool) {
	price, sign := p.exitPrice(t), market.Points(p.Plan.Side)
	switch {
	case (price-p.Stop())*sign <= 0:
		return price - sign*slippage, ExitStop, true
	case p.Plan.Target != 0 && (price-p.Plan.Target)*sign >= 0:
		return p.Plan.Target, ExitTarget, true
	}
	return 0, "", false
}

// OpenResult is the net money of the position if it closed at the tick.
func (p Position) OpenResult(t market.Tick, costPerSide risk.Money) risk.Money {
	return p.Banked + p.result(p.exitPrice(t), costPerSide)
}

// ExitAt is the price a market order closing the position would get.
func (p Position) ExitAt(t market.Tick) market.Points { return p.exitPrice(t) }

// Close turns the position into a closed trade.
func (p Position) Close(at time.Time, exit market.Points, reason ExitReason, costPerSide risk.Money) Trade {
	if reason == ExitStop {
		_, reason = p.stop()
	}
	return Trade{Position: p, ClosedAt: at, Exit: exit, ExitReason: reason,
		Net: p.Banked + p.result(exit, costPerSide)}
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

// R is the result in units of the risk taken: -1 is a full stop.
func (t Trade) R() float64 {
	if t.Plan.Risk <= 0 {
		return 0
	}
	return float64(t.Net) / float64(t.Plan.Risk)
}
