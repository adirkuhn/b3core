// Package application runs the trading day: it reads the market, asks the
// signs, the risk gate and the advisor, and sends orders to the broker.
package application

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/advice"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

// Feed is the market data of a broker, a recording or a replay.
type Feed interface {
	// History returns the last closed bars of a frame of a minute or more, the
	// oldest first.
	History(ctx context.Context, symbol string, frame market.Timeframe, count int) ([]market.Bar, error)
	// Ticks returns the trades since the last call, the oldest first. A replay
	// returns io.EOF when it ends.
	Ticks(ctx context.Context, symbol string) ([]market.Tick, error)
}

// Clock tells the time. A replay tells the time of its ticks.
type Clock interface{ Now() time.Time }

// Fill is an executed order.
type Fill struct {
	ID    string
	Price market.Points
	At    time.Time
	// Note tells what went wrong after the fill, such as a stop that did not
	// move: the order filled all the same.
	Note string
}

// Broker executes orders, in simulation or in the market.
type Broker interface {
	// Open sends a market order with its stop and target.
	Open(ctx context.Context, symbol string, plan risk.Plan, last market.Tick) (Fill, error)
	// Close sends a market order that closes the position.
	Close(ctx context.Context, pos trade.Position, last market.Tick) (Fill, error)
	// Reduce closes some contracts of the position, the partial, and moves
	// the stop of the rest.
	Reduce(ctx context.Context, pos trade.Position, contracts int, stop market.Points, last market.Tick) (Fill, error)
	// Add sends a market order of more contracts on the side of the
	// position, which share its stop.
	Add(ctx context.Context, pos trade.Position, contracts int, stop market.Points, last market.Tick) (Fill, error)
	// MoveStop moves the stop of the position, keeping its target.
	MoveStop(ctx context.Context, pos trade.Position, stop market.Points) error
	// Exited tells whether the position closed by its stop or target, as of a
	// tick.
	Exited(ctx context.Context, pos trade.Position, last market.Tick) (Fill, trade.ExitReason, bool, error)
	// Open positions of the symbol that the broker holds; none in simulation.
	Positions(ctx context.Context, symbol string) (int, error)
}

// FrameSummary is what the advisor reads of one frame.
type FrameSummary struct {
	Frame market.Timeframe
	Votes []signal.Vote
	// Recent are the last closed bars, the oldest first.
	Recent []market.Bar
}

// AdviceRequest is a trade the signs agree on, for the advisor to judge.
type AdviceRequest struct {
	Symbol     string
	At         time.Time
	Side       signal.Direction
	Score      int
	Plan       risk.Plan
	VWAP       float64
	ATR        float64
	Frames     []FrameSummary
	DayResult  risk.Money
	TradesDone int
}

// Advisor is an AI model that judges a trade.
type Advisor interface {
	Name() string
	Advise(ctx context.Context, req AdviceRequest) (advice.Advice, error)
}

// Outcome is what came of a check for an entry.
type Outcome string

// The outcomes.
const (
	OutcomeSkipped Outcome = "skipped"
	OutcomeRefused Outcome = "refused"
	OutcomeOpened  Outcome = "opened"
	OutcomeError   Outcome = "error"
)

// Decision is one check for an entry, kept in the journal.
type Decision struct {
	At        time.Time
	Symbol    string
	Mode      string
	Outcome   Outcome
	Reason    string
	Side      signal.Direction
	Score     int
	Against   []string
	Plan      *risk.Plan
	Advice    *advice.Advice
	AdviceErr string
}

// Journal keeps the decisions and trades.
type Journal interface {
	RecordDecision(ctx context.Context, d Decision) error
	RecordTrade(ctx context.Context, t trade.Trade) error
	// Trades returns the closed trades of the mode, the oldest first.
	Trades(ctx context.Context) ([]trade.Trade, error)
}
