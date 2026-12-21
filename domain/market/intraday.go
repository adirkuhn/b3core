package market

import (
	"math"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
)

const (
	// IntradayMinutes is the length of a stored candle. Longer ones are joined
	// from it.
	IntradayMinutes = 5
	// IntradaySessions is how many sessions B3 keeps its trades online.
	IntradaySessions = 20
)

// Trading hours in minutes since midnight.
const (
	opening = 10 * 60
	closing = 18 * 60
)

// centTolerance tells apart prices that differ by a cent, not by rounding.
const centTolerance = 0.006

// IntradayBar is the trading of a part of a session. Start is São Paulo time.
type IntradayBar struct {
	Start    time.Time
	Open     float64
	High     float64
	Low      float64
	Close    float64
	Trades   int
	Quantity int64
	Volume   float64
	// Provisional candles come from the delayed prices of today, one per
	// minute. They know no trades, and shorter moves are missing.
	Provisional bool
}

// MinutePrice is the price of an asset at a minute of today.
type MinutePrice struct {
	At    time.Time
	Price float64
}

// ProvisionalBars returns the candles of today until the official ones exist.
// The prices are ordered by time.
func ProvisionalBars(prices []MinutePrice) []IntradayBar {
	bars := make([]IntradayBar, len(prices))
	for i, p := range prices {
		bars[i] = IntradayBar{Start: p.At, Open: p.Price, High: p.Price, Low: p.Price, Close: p.Price, Provisional: true}
	}
	return JoinIntraday(bars, IntradayMinutes)
}

// IntradayDay is a session of an asset, oldest candle first. Times without
// trades have no candle.
type IntradayDay struct {
	Ticker string
	Bars   []IntradayBar
}

// Matches reports whether the candles add up to the daily bar. The quantity
// must be equal too, because a hole in the middle of a session leaves the
// prices of the day intact.
func (d IntradayDay) Matches(daily AssetBar) bool {
	if len(d.Bars) == 0 {
		return false
	}
	sum := d.Bars[0]
	for _, b := range d.Bars[1:] {
		sum.add(b)
	}
	same := func(a, b float64) bool { return math.Abs(a-b) < centTolerance }
	return same(sum.Open, daily.Open) && same(sum.High, daily.High) && same(sum.Low, daily.Low) &&
		same(sum.Close, daily.Close) && sum.Quantity == daily.Quantity
}

// add extends a candle by a later one.
func (b *IntradayBar) add(next IntradayBar) {
	b.High, b.Low, b.Close = max(b.High, next.High), min(b.Low, next.Low), next.Close
	b.Trades, b.Quantity, b.Volume = b.Trades+next.Trades, b.Quantity+next.Quantity, b.Volume+next.Volume
}

// JoinIntraday joins candles into longer ones that never pass the end of a session.
func JoinIntraday(bars []IntradayBar, minutes int) []IntradayBar {
	var out []IntradayBar
	for _, b := range bars {
		b.Start = candleStart(b.Start, minutes)
		if n := len(out); n > 0 && out[n-1].Start.Equal(b.Start) {
			out[n-1].add(b)
			continue
		}
		out = append(out, b)
	}
	return out
}

// candleStart returns the start of the candle that a moment belongs to. From
// one hour on, candles count from the opening, and the closing call belongs to
// the last one.
func candleStart(at time.Time, minutes int) time.Time {
	minute := at.Hour()*60 + at.Minute()
	if minutes < 60 {
		return calendar.At(at, minute-minute%minutes)
	}
	since := min(max(minute, opening), closing-1) - opening
	return calendar.At(at, opening+since-since%minutes)
}
