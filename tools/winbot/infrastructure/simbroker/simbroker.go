// Package simbroker fills orders against the live market without sending
// them anywhere. Market orders fill at the book with slippage; targets fill at
// their price.
package simbroker

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

// Broker is a simulated broker.
type Broker struct {
	slippage market.Points
	next     atomic.Int64
}

// New fills market orders slippage points worse than the book.
func New(slippage market.Points) *Broker { return &Broker{slippage: slippage} }

func price(side signal.Direction, t market.Tick) market.Points {
	switch side {
	case signal.Long:
		return t.BuyPrice()
	case signal.Short:
		return t.SellPrice()
	}
	return t.Last
}

// Open buys at the ask or sells at the bid.
func (b *Broker) Open(_ context.Context, _ string, plan risk.Plan, last market.Tick) (application.Fill, error) {
	id := fmt.Sprintf("sim-%d", b.next.Add(1))
	return application.Fill{ID: id, Price: price(plan.Side, last) + market.Points(plan.Side)*b.slippage, At: last.At}, nil
}

// Close sells a long at the bid or buys a short back at the ask.
func (b *Broker) Close(_ context.Context, pos trade.Position, last market.Tick) (application.Fill, error) {
	side := -pos.Plan.Side
	return application.Fill{ID: pos.ID, Price: price(side, last) + market.Points(side)*b.slippage, At: last.At}, nil
}

// Reduce fills the partial at its price, a limit order, or at the book if
// the price went past it.
func (b *Broker) Reduce(_ context.Context, pos trade.Position, _ int, _ market.Points, last market.Tick) (application.Fill, error) {
	exit, _, _ := pos.NextPartial()
	if !pos.PartialDue(last) {
		side := -pos.Plan.Side
		exit = price(side, last) + market.Points(side)*b.slippage
	}
	return application.Fill{ID: pos.ID, Price: exit, At: last.At}, nil
}

// Add buys more of a long at the ask or sells more of a short at the bid.
func (b *Broker) Add(_ context.Context, pos trade.Position, _ int, _ market.Points, last market.Tick) (application.Fill, error) {
	return application.Fill{ID: pos.ID, Price: price(pos.Plan.Side, last) + market.Points(pos.Plan.Side)*b.slippage, At: last.At}, nil
}

// MoveStop has nothing to send: the position follows its own stop.
func (b *Broker) MoveStop(context.Context, trade.Position, market.Points) error { return nil }

// Exited checks the tick against the stop and target.
func (b *Broker) Exited(_ context.Context, pos trade.Position, last market.Tick) (application.Fill, trade.ExitReason, bool, error) {
	exit, reason, ok := pos.SimulatedExit(last, b.slippage)
	if !ok {
		return application.Fill{}, "", false, nil
	}
	return application.Fill{ID: pos.ID, Price: exit, At: last.At}, reason, true, nil
}

// Positions is always none: nothing is in a real broker.
func (b *Broker) Positions(context.Context, string) (int, error) { return 0, nil }
