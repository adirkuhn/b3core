// Package market holds the trades of the mini index future and the bars built
// from them.
package market

import (
	"fmt"
	"time"
)

// Points is a price of the mini index, in index points. Prices move in steps
// of TickSize.
type Points int64

// TickSize is the smallest move of the mini index.
const TickSize Points = 5

// RoundDown places a price on the step at or below it.
func RoundDown(p Points) Points { return p - mod(p) }

// RoundUp places a price on the step at or above it.
func RoundUp(p Points) Points {
	if m := mod(p); m != 0 {
		return p - m + TickSize
	}
	return p
}

func mod(p Points) Points { return ((p % TickSize) + TickSize) % TickSize }

// Tick is one trade of the market, with the best bid and ask after it.
type Tick struct {
	At     time.Time
	Last   Points
	Bid    Points
	Ask    Points
	Volume int64
}

// BuyPrice is what an order to buy at the market gets: the ask, or the last
// trade when it printed over an old ask, as the recorded book of a fast
// move is.
func (t Tick) BuyPrice() Points {
	if t.Ask <= 0 {
		return t.Last
	}
	return max(t.Ask, t.Last)
}

// Booked tells whether the tick has a book on both sides, so that its
// prices can be traded: in an auction one side is empty and the last is a
// price no one traded at.
func (t Tick) Booked() bool { return t.Bid > 0 && t.Ask > 0 }

// SellPrice is what an order to sell at the market gets: the bid, or the
// last trade when it printed under an old bid.
func (t Tick) SellPrice() Points {
	switch {
	case t.Bid <= 0:
		return t.Last
	case t.Last <= 0:
		return t.Bid
	}
	return min(t.Bid, t.Last)
}

// Timeframe is the length of a bar.
type Timeframe time.Duration

// The frames the bot reads.
const (
	S5  = Timeframe(5 * time.Second)
	S30 = Timeframe(30 * time.Second)
	M1  = Timeframe(time.Minute)
	M2  = Timeframe(2 * time.Minute)
	M5  = Timeframe(5 * time.Minute)
	M15 = Timeframe(15 * time.Minute)
	M30 = Timeframe(30 * time.Minute)
	H1  = Timeframe(time.Hour)
)

// Frames lists every frame, the longest first.
var Frames = []Timeframe{H1, M30, M15, M5, M2, M1, S30, S5}

var names = map[Timeframe]string{S5: "5s", S30: "30s", M1: "1m", M2: "2m", M5: "5m", M15: "15m", M30: "30m", H1: "60m"}

func (f Timeframe) String() string {
	if name, ok := names[f]; ok {
		return name
	}
	return time.Duration(f).String()
}

// Duration is the length of the frame.
func (f Timeframe) Duration() time.Duration { return time.Duration(f) }

// ParseTimeframe reads a frame as String writes it.
func ParseTimeframe(name string) (Timeframe, error) {
	for frame, n := range names {
		if n == name {
			return frame, nil
		}
	}
	return 0, fmt.Errorf("unknown timeframe %q: use 5s, 30s, 1m, 2m, 5m, 15m, 30m or 60m", name)
}

// Bar is the trading of one frame. Start is its first instant.
type Bar struct {
	Start                  time.Time
	Frame                  Timeframe
	Open, High, Low, Close Points
	Volume                 int64
}

// End is the first instant after the bar.
func (b Bar) End() time.Time { return b.Start.Add(b.Frame.Duration()) }

// Up tells whether the bar closed above its open.
func (b Bar) Up() bool { return b.Close > b.Open }

// Down tells whether the bar closed below its open.
func (b Bar) Down() bool { return b.Close < b.Open }
