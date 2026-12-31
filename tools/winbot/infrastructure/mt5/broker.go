package mt5

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

// Account is what the terminal tells of its account.
type Account struct {
	Mode         string `json:"account_mode"` // demo, contest or real
	TradeAllowed bool   `json:"trade_allowed"`
	Live         bool   `json:"live"`
}

// Hello asks the terminal for its account.
func Hello(ctx context.Context, c Caller) (Account, error) {
	var a Account
	err := c.Call(ctx, "hello", nil, &a)
	return a, err
}

// Broker sends real orders through the terminal. The stop and target live in
// the terminal, so they hold even if the bot stops.
type Broker struct {
	c         Caller
	offset    time.Duration
	deviation int
	every     time.Duration

	mu      sync.Mutex
	checked map[string]time.Time
}

// NewBroker sends orders with a deviation in points and checks a position at
// most once every interval.
func NewBroker(c Caller, offset time.Duration, deviation int, every time.Duration) *Broker {
	return &Broker{c: c, offset: offset, deviation: deviation, every: every, checked: map[string]time.Time{}}
}

// Open sends a market order, then places the stop and target.
func (b *Broker) Open(ctx context.Context, symbol string, plan risk.Plan, last market.Tick) (application.Fill, error) {
	side := "buy"
	if plan.Side == signal.Short {
		side = "sell"
	}
	var res struct {
		Ticket int64   `json:"ticket"`
		Price  float64 `json:"price"`
	}
	err := b.c.Call(ctx, "open", map[string]any{
		"symbol": symbol, "side": side, "volume": plan.Contracts, "deviation": b.deviation,
		"stop_points": plan.StopPoints(), "target_points": plan.TargetPoints(),
	}, &res)
	if err != nil {
		return application.Fill{}, err
	}
	price, err := points(res.Price)
	if err != nil || price == 0 || res.Ticket <= 0 {
		return application.Fill{}, fmt.Errorf("open: bad fill %+v", res)
	}
	return application.Fill{ID: strconv.FormatInt(res.Ticket, 10), Price: price, At: last.At}, nil
}

// Close sends a market order that closes the position.
func (b *Broker) Close(ctx context.Context, pos trade.Position, last market.Tick) (application.Fill, error) {
	var res struct {
		Price float64 `json:"price"`
	}
	if err := b.c.Call(ctx, "close", map[string]any{"symbol": pos.Symbol, "ticket": ticket(pos), "deviation": b.deviation}, &res); err != nil {
		return application.Fill{}, err
	}
	price, err := points(res.Price)
	if err != nil || price == 0 {
		return application.Fill{}, fmt.Errorf("close: bad price %v", res.Price)
	}
	return application.Fill{ID: pos.ID, Price: price, At: last.At}, nil
}

// Reduce closes some contracts of the position and moves the stop of the
// rest. A stop that did not move is told in the note of the fill: the old one
// holds in the terminal.
func (b *Broker) Reduce(ctx context.Context, pos trade.Position, contracts int, stop market.Points, last market.Tick) (application.Fill, error) {
	var res struct {
		Price     float64 `json:"price"`
		StopMoved bool    `json:"stop_moved"`
		Error     string  `json:"error"`
	}
	args := map[string]any{"symbol": pos.Symbol, "ticket": ticket(pos), "volume": contracts, "sl": stop, "deviation": b.deviation}
	if err := b.c.Call(ctx, "reduce", args, &res); err != nil {
		return application.Fill{}, err
	}
	price, err := points(res.Price)
	if err != nil || price == 0 {
		return application.Fill{}, fmt.Errorf("partial: bad price %v", res.Price)
	}
	fill := application.Fill{ID: pos.ID, Price: price, At: last.At}
	if !res.StopMoved {
		fill.Note = "the stop did not move, the old one holds: " + res.Error
	}
	return fill, nil
}

// Add sends a market order of more contracts on the side of the position
// and moves its stop. A stop that did not move is told in the note of the
// fill: the old one holds every contract in the terminal.
func (b *Broker) Add(ctx context.Context, pos trade.Position, contracts int, stop market.Points, last market.Tick) (application.Fill, error) {
	var res struct {
		Price     float64 `json:"price"`
		StopMoved bool    `json:"stop_moved"`
		Error     string  `json:"error"`
	}
	args := map[string]any{"symbol": pos.Symbol, "ticket": ticket(pos), "volume": contracts, "sl": stop, "deviation": b.deviation}
	if err := b.c.Call(ctx, "add", args, &res); err != nil {
		return application.Fill{}, err
	}
	price, err := points(res.Price)
	if err != nil || price == 0 {
		return application.Fill{}, fmt.Errorf("add: bad price %v", res.Price)
	}
	fill := application.Fill{ID: pos.ID, Price: price, At: last.At}
	if !res.StopMoved {
		fill.Note = "the stop did not move, the old one holds: " + res.Error
	}
	return fill, nil
}

// MoveStop moves the stop of the position in the terminal, keeping its
// target.
func (b *Broker) MoveStop(ctx context.Context, pos trade.Position, stop market.Points) error {
	var res struct {
		SL float64 `json:"sl"`
	}
	return b.c.Call(ctx, "move_stop", map[string]any{"symbol": pos.Symbol, "ticket": ticket(pos), "sl": stop}, &res)
}

func ticket(pos trade.Position) int64 {
	n, _ := strconv.ParseInt(pos.ID, 10, 64)
	return n
}

// Exited asks the terminal whether the position closed by its stop or target.
func (b *Broker) Exited(ctx context.Context, pos trade.Position, last market.Tick) (application.Fill, trade.ExitReason, bool, error) {
	b.mu.Lock()
	if time.Since(b.checked[pos.ID]) < b.every {
		b.mu.Unlock()
		return application.Fill{}, "", false, nil
	}
	b.checked[pos.ID] = time.Now()
	b.mu.Unlock()
	var res struct {
		Open   bool    `json:"open"`
		Price  float64 `json:"price"`
		Ms     int64   `json:"ms"`
		Reason string  `json:"reason"`
	}
	if err := b.c.Call(ctx, "position", map[string]any{"ticket": ticket(pos)}, &res); err != nil {
		return application.Fill{}, "", false, err
	}
	if res.Open {
		return application.Fill{}, "", false, nil
	}
	price, err := points(res.Price)
	if err != nil {
		return application.Fill{}, "", false, err
	}
	reason := map[string]trade.ExitReason{"stop": trade.ExitStop, "target": trade.ExitTarget}[res.Reason]
	if reason == "" {
		reason = trade.ExitBroker
	}
	return application.Fill{ID: pos.ID, Price: price, At: time.UnixMilli(res.Ms).Add(-b.offset).UTC()}, reason, true, nil
}

// Positions counts the open positions of the symbol in the terminal.
func (b *Broker) Positions(ctx context.Context, symbol string) (int, error) {
	var n int
	err := b.c.Call(ctx, "positions", map[string]any{"symbol": symbol}, &n)
	return n, err
}
