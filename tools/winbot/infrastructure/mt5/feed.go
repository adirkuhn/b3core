package mt5

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// Brokers of B3 run their MetaTrader 5 servers on the time of Brasília and
// give it as if it were UTC.
const DefaultServerOffset = -3 * time.Hour

// maxPrice bounds the prices taken from the terminal.
const maxPrice = 10_000_000

// Feed reads the bars and ticks of the terminal.
type Feed struct {
	c       Caller
	clock   application.Clock
	offset  time.Duration
	backlog time.Duration

	cursor int64 // milliseconds on the server clock
	seen   int   // ticks already taken at the cursor
	last   market.Points
}

// NewFeed reads through a bridge. The server offset is the clock of the
// server less UTC; the backlog is how far back the first read of ticks goes,
// so that the 5 and 30 second bars have history.
func NewFeed(c Caller, clock application.Clock, offset, backlog time.Duration) *Feed {
	return &Feed{c: c, clock: clock, offset: offset, backlog: backlog}
}

func (f *Feed) utc(serverMs int64) time.Time { return time.UnixMilli(serverMs).Add(-f.offset).UTC() }

func points(p float64) (market.Points, error) {
	if math.IsNaN(p) || p < 0 || p > maxPrice {
		return 0, fmt.Errorf("price %v out of range", p)
	}
	return market.Points(math.Round(p)), nil
}

type rawBar struct {
	T     int64   `json:"t"`
	Open  float64 `json:"o"`
	High  float64 `json:"h"`
	Low   float64 `json:"l"`
	Close float64 `json:"c"`
	V     int64   `json:"v"`
}

// History reads the last closed bars of a frame.
func (f *Feed) History(ctx context.Context, symbol string, frame market.Timeframe, count int) ([]market.Bar, error) {
	var raw []rawBar
	if err := f.c.Call(ctx, "bars", map[string]any{"symbol": symbol, "frame": frame.String(), "count": count}, &raw); err != nil {
		return nil, err
	}
	return f.bars(raw, frame)
}

// RangeBars reads the bars of a frame that start from from to before to.
func (f *Feed) RangeBars(ctx context.Context, symbol string, frame market.Timeframe, from, to time.Time) ([]market.Bar, error) {
	var raw []rawBar
	args := map[string]any{"symbol": symbol, "frame": frame.String(), "from_s": f.server(from).Unix(), "to_s": f.server(to).Unix()}
	if err := f.c.Call(ctx, "rates_range", args, &raw); err != nil {
		return nil, err
	}
	return f.bars(raw, frame)
}

// RangeTrades reads the trades of a past range, at most an hour.
func (f *Feed) RangeTrades(ctx context.Context, symbol string, from, to time.Time) ([]market.Tick, error) {
	var raw []rawTick
	args := map[string]any{"symbol": symbol, "from_ms": f.server(from).UnixMilli(), "to_ms": f.server(to).UnixMilli()}
	if err := f.c.Call(ctx, "ticks_range", args, &raw); err != nil {
		return nil, err
	}
	out := make([]market.Tick, 0, len(raw))
	for _, r := range raw {
		last, err1 := points(r.Last)
		bid, err2 := points(r.Bid)
		ask, err3 := points(r.Ask)
		if err1 != nil || err2 != nil || err3 != nil || last == 0 || r.V <= 0 {
			continue
		}
		out = append(out, market.Tick{At: f.utc(r.Ms), Last: last, Bid: bid, Ask: ask, Volume: r.V})
	}
	return out, nil
}

// server is a time on the clock of the server.
func (f *Feed) server(t time.Time) time.Time { return t.Add(f.offset) }

func (f *Feed) bars(raw []rawBar, frame market.Timeframe) ([]market.Bar, error) {
	out := make([]market.Bar, 0, len(raw))
	for _, r := range raw {
		var b market.Bar
		var err error
		prices := []*market.Points{&b.Open, &b.High, &b.Low, &b.Close}
		for i, p := range []float64{r.Open, r.High, r.Low, r.Close} {
			if *prices[i], err = points(p); err != nil {
				return nil, fmt.Errorf("bar of %s: %w", frame, err)
			}
		}
		if b.Low > min(b.Open, b.Close) || b.High < max(b.Open, b.Close) || r.V < 0 {
			continue
		}
		b.Start, b.Frame, b.Volume = f.utc(r.T*1000), frame, r.V
		out = append(out, b)
	}
	return out, nil
}

type rawTick struct {
	Ms   int64   `json:"ms"`
	Last float64 `json:"last"`
	Bid  float64 `json:"bid"`
	Ask  float64 `json:"ask"`
	V    int64   `json:"v"`
}

// Ticks reads the ticks since the last call. A tick of quotes only carries
// the last trade price before it.
func (f *Feed) Ticks(ctx context.Context, symbol string) ([]market.Tick, error) {
	if f.cursor == 0 {
		f.cursor = f.clock.Now().Add(f.offset).Add(-f.backlog).UnixMilli()
	}
	var raw []rawTick
	if err := f.c.Call(ctx, "ticks", map[string]any{"symbol": symbol, "since_ms": f.cursor}, &raw); err != nil {
		return nil, err
	}
	out := make([]market.Tick, 0, len(raw))
	skip := f.seen
	for _, r := range raw {
		if r.Ms < f.cursor {
			continue
		}
		if r.Ms == f.cursor && skip > 0 {
			skip--
			continue
		}
		last, err1 := points(r.Last)
		bid, err2 := points(r.Bid)
		ask, err3 := points(r.Ask)
		if err1 != nil || err2 != nil || err3 != nil || r.V < 0 {
			continue
		}
		if last == 0 {
			last = f.last
		}
		if r.Ms > f.cursor {
			f.cursor, f.seen = r.Ms, 0
		}
		f.seen++
		if last == 0 {
			continue
		}
		f.last = last
		out = append(out, market.Tick{At: f.utc(r.Ms), Last: last, Bid: bid, Ask: ask, Volume: r.V})
	}
	return out, nil
}
