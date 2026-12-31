package application_test

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/advice"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

var brt = time.FixedZone("BRT", -3*3600)

// start is when the ticks begin, 11:00 in Brasília.
var start = time.Date(2026, 12, 29, 11, 0, 0, 0, brt)

// trend builds n bars of a frame that end at end, rising (step > 0) or
// falling three bars, then pulling back two thirds of it two bars.
func trend(frame market.Timeframe, n int, step market.Points, end time.Time) []market.Bar {
	out := make([]market.Bar, n)
	price := market.Points(130000)
	first := end.Add(-time.Duration(n) * frame.Duration())
	for i := range n {
		move := step
		if i%5 >= 3 {
			move = -step * 2 / 3
		}
		open := price
		price += move
		b := market.Bar{Start: first.Add(time.Duration(i) * frame.Duration()), Frame: frame, Open: open, Close: price, Volume: 100}
		if price > open {
			b.High, b.Low = price+5, open
		} else {
			b.High, b.Low = open, price-5
		}
		out[i] = b
	}
	return out
}

// path is one tick a second from start, moving dir 5 points a tick with a
// pullback of one tick in three, and a volume that grows.
func path(from market.Points, dir market.Points, seconds int) []market.Tick {
	out := make([]market.Tick, seconds)
	price := from
	for i := range seconds {
		if i%3 == 2 {
			price -= dir * 5
		} else {
			price += dir * 5
		}
		out[i] = market.Tick{At: start.Add(time.Duration(i) * time.Second), Last: price, Bid: price - 5, Ask: price, Volume: int64(1 + i/30)}
	}
	return out
}

type fakeFeed struct {
	mu      sync.Mutex
	history map[market.Timeframe][]market.Bar
	batches [][]market.Tick
	clock   *fakeClock
}

func (f *fakeFeed) History(_ context.Context, _ string, frame market.Timeframe, count int) ([]market.Bar, error) {
	bars := f.history[frame]
	return bars[max(0, len(bars)-count):], nil
}

func (f *fakeFeed) Ticks(context.Context, string) ([]market.Tick, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.batches) == 0 {
		return nil, io.EOF
	}
	batch := f.batches[0]
	f.batches = f.batches[1:]
	if len(batch) > 0 {
		f.clock.set(batch[len(batch)-1].At.Add(100 * time.Millisecond))
	}
	return batch, nil
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) set(t time.Time) { c.mu.Lock(); c.now = t; c.mu.Unlock() }
func (c *fakeClock) Now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

type fakeBroker struct {
	opened    []risk.Plan
	closed    int
	positions int
	// exit, when set, closes the position on the next check.
	exit *application.Fill
	why  trade.ExitReason
	// reduced are the contracts and new stops of the partials.
	reduced [][2]market.Points
	moved   []market.Points
	// added are the stops sent with each contract added.
	added []market.Points
}

func (b *fakeBroker) Add(_ context.Context, pos trade.Position, _ int, stop market.Points, last market.Tick) (application.Fill, error) {
	b.added = append(b.added, stop)
	price := last.BuyPrice()
	if pos.Plan.Side < 0 {
		price = last.SellPrice()
	}
	return application.Fill{ID: pos.ID, Price: price, At: last.At}, nil
}

func (b *fakeBroker) MoveStop(_ context.Context, _ trade.Position, stop market.Points) error {
	b.moved = append(b.moved, stop)
	return nil
}

func (b *fakeBroker) Reduce(_ context.Context, pos trade.Position, contracts int, stop market.Points, last market.Tick) (application.Fill, error) {
	b.reduced = append(b.reduced, [2]market.Points{market.Points(contracts), stop})
	return application.Fill{ID: pos.ID, Price: pos.ExitAt(last), At: last.At}, nil
}

func (b *fakeBroker) Open(_ context.Context, _ string, plan risk.Plan, last market.Tick) (application.Fill, error) {
	b.opened = append(b.opened, plan)
	return application.Fill{ID: "1", Price: plan.Entry, At: last.At}, nil
}

func (b *fakeBroker) Close(_ context.Context, pos trade.Position, last market.Tick) (application.Fill, error) {
	b.closed++
	return application.Fill{Price: pos.ExitAt(last), At: last.At}, nil
}

func (b *fakeBroker) Exited(_ context.Context, pos trade.Position, last market.Tick) (application.Fill, trade.ExitReason, bool, error) {
	// The exit comes at its time, so that the ticks before it are followed.
	if b.exit != nil && !last.At.Before(b.exit.At) {
		fill := *b.exit
		b.exit = nil
		return fill, b.why, true, nil
	}
	return application.Fill{}, "", false, nil
}

func (b *fakeBroker) Positions(context.Context, string) (int, error) { return b.positions, nil }

type fakeAdvisor struct {
	advice advice.Advice
	err    error
	calls  int
}

func (a *fakeAdvisor) Name() string { return "fake" }

func (a *fakeAdvisor) Advise(_ context.Context, req application.AdviceRequest) (advice.Advice, error) {
	a.calls++
	if a.err != nil {
		return advice.Advice{}, a.err
	}
	if len(req.Frames) == 0 || req.Plan.Contracts == 0 {
		return advice.Advice{}, errors.New("empty request")
	}
	return a.advice, nil
}

type fakeJournal struct {
	mu        sync.Mutex
	decisions []application.Decision
	trades    []trade.Trade
}

func (j *fakeJournal) RecordDecision(_ context.Context, d application.Decision) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.decisions = append(j.decisions, d)
	return nil
}

func (j *fakeJournal) RecordTrade(_ context.Context, t trade.Trade) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.trades = append(j.trades, t)
	return nil
}

func (j *fakeJournal) Trades(context.Context) ([]trade.Trade, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]trade.Trade(nil), j.trades...), nil
}

func (j *fakeJournal) last() application.Decision {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.decisions) == 0 {
		return application.Decision{}
	}
	return j.decisions[len(j.decisions)-1]
}

func (j *fakeJournal) opened() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	n := 0
	for _, d := range j.decisions {
		if d.Outcome == application.OutcomeOpened {
			n++
		}
	}
	return n
}
