package signal

import (
	"fmt"
	"math"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/indicator"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// The setups: signs of an entry well known to traders, each pointing a way
// only on the bars it fires on.
const (
	// Cross: the EMA 9 crossed the EMA 21 in the last crossBars bars and
	// stays on that side.
	Cross Check = "cross"
	// Larry91: the EMA 9 turned up, and the bar after the turn closed over
	// the high of the bar of the turn; or the mirror down (setup 9.1 of
	// Larry Williams).
	Larry91 Check = "larry91"
	// OpeningRange: the close over the high, or under the low, of the first
	// openingMinutes of the session, once they closed.
	OpeningRange Check = "orb"
	// Bollinger: a close outside a Bollinger band (20, 2) and then a strong
	// bar that closes back inside it ("fechou fora, fechou dentro").
	Bollinger Check = "bollinger"
	// Donchian: the close over the high, or under the low, of the
	// donchianBars bars before it.
	Donchian Check = "donchian"
	// RSI2: the RSI 2 under 10 with the close over the EMA 50, a dip in a
	// rise, or over 90 under it (Larry Connors).
	RSI2 Check = "rsi2"
	// VWAPTouch: a bar of the last vwapTouchBars touched the VWAP and the
	// last bar turned away from it, up over it or down under it.
	VWAPTouch Check = "vwap_touch"
	// RSIBreak: the RSI 14 broke the line of its last two falling highs,
	// from over 60, while the price is still under its high of the same
	// stretch; or the mirror ("rompimento antecipado do IFR").
	RSIBreak Check = "rsi_break"
)

const (
	crossBars      = 3
	openingMinutes = 30
	donchianBars   = 20
	vwapTouchBars  = 3
	// The early break of the RSI, as the daily scan of b3core reads it.
	rsiPivotBars   = 5
	rsiMinGap      = 5
	rsiMaxGap      = 60
	rsiMaxLineAge  = 120
	rsiClearance   = 1
	rsiStrong      = 10
	bollingerBars  = 20
	strongBody     = 0.5
	hugeRange      = 2
	usualRangeBars = 14
)

func cross(bars []market.Bar) (Direction, string) {
	closes := indicator.Closes(bars)
	fast, slow := indicator.EMA(closes, 9), indicator.EMA(closes, 21)
	n := len(bars)
	side := func(i int) Direction { return both(fast[i] > slow[i], fast[i] < slow[i]) }
	now := side(n - 1)
	detail := fmt.Sprintf("EMA9 %.0f, EMA21 %.0f", fast[n-1], slow[n-1])
	for i := n - 1; i > n-1-crossBars && i > 21; i-- {
		if side(i) != now {
			return None, detail
		}
		if side(i-1) != now {
			return now, detail + fmt.Sprintf(", crossed %d bars ago", n-1-i)
		}
	}
	return None, detail + ", no cross in the last bars"
}

func larry91(bars []market.Bar) (Direction, string) {
	ema := indicator.EMA(indicator.Closes(bars), 9)
	n := len(bars)
	turn, last := n-2, bars[n-1]
	detail := fmt.Sprintf("EMA9 %.0f", ema[n-1])
	if turn < 11 {
		return None, detail
	}
	up := ema[turn] > ema[turn-1] && ema[turn-1] <= ema[turn-2] && last.Close > bars[turn].High
	down := ema[turn] < ema[turn-1] && ema[turn-1] >= ema[turn-2] && last.Close < bars[turn].Low
	return both(up, down), detail
}

func openingRange(bars, session []market.Bar, lv Levels) (Direction, string) {
	if lv.RangeOwn {
		if lv.RangeHigh <= 0 || lv.RangeLow <= 0 {
			return None, "the opening range is not closed"
		}
		close := bars[len(bars)-1].Close
		return both(close > lv.RangeHigh, close < lv.RangeLow), fmt.Sprintf("range %d-%d, close %d", lv.RangeLow, lv.RangeHigh, close)
	}
	if len(session) == 0 {
		return None, "no session"
	}
	end := session[0].Start.Add(openingMinutes * time.Minute)
	if session[len(session)-1].Start.Before(end) {
		return None, "the opening range is not closed"
	}
	high, low := session[0].High, session[0].Low
	for _, b := range session {
		if !b.Start.Before(end) {
			break
		}
		high, low = max(high, b.High), min(low, b.Low)
	}
	close := bars[len(bars)-1].Close
	return both(close > high, close < low), fmt.Sprintf("range %d-%d, close %d", low, high, close)
}

// bands are the Bollinger bands (20, 2) of the last bar.
func bands(bars []market.Bar) (lower, upper float64) {
	closes := indicator.Closes(bars[len(bars)-bollingerBars:])
	var mean, sq float64
	for _, c := range closes {
		mean += c
	}
	mean /= bollingerBars
	for _, c := range closes {
		sq += (c - mean) * (c - mean)
	}
	sd := math.Sqrt(sq / bollingerBars)
	return mean - 2*sd, mean + 2*sd
}

func usualRange(bars []market.Bar) float64 {
	bars = bars[max(0, len(bars)-usualRangeBars):]
	var sum float64
	for _, b := range bars {
		sum += float64(b.High - b.Low)
	}
	return sum / float64(len(bars))
}

func bollinger(bars []market.Bar) (Direction, string) {
	n := len(bars)
	before, now := bars[n-2], bars[n-1]
	lowerBefore, upperBefore := bands(bars[:n-1])
	lower, upper := bands(bars)
	span := float64(now.High - now.Low)
	detail := fmt.Sprintf("bands %.0f-%.0f, close %d", lower, upper, now.Close)
	if span <= 0 || math.Abs(float64(now.Close-now.Open)) < strongBody*span || span > hugeRange*usualRange(bars[:n-1]) {
		return None, detail
	}
	c, cb := float64(now.Close), float64(before.Close)
	return both(cb < lowerBefore && c > lower && now.Up(), cb > upperBefore && c < upper && now.Down()), detail
}

func donchian(bars []market.Bar) (Direction, string) {
	n := len(bars)
	window := bars[n-1-donchianBars : n-1]
	high, low := window[0].High, window[0].Low
	for _, b := range window {
		high, low = max(high, b.High), min(low, b.Low)
	}
	close := bars[n-1].Close
	return both(close > high, close < low), fmt.Sprintf("channel %d-%d, close %d", low, high, close)
}

func rsi2(bars []market.Bar) (Direction, string) {
	closes := indicator.Closes(bars)
	if len(closes) < 51 {
		return None, "too few bars"
	}
	rsi, ema := indicator.RSI(closes, 2), indicator.Last(indicator.EMA(closes, 50))
	close := closes[len(closes)-1]
	return both(rsi < 10 && close > ema, rsi > 90 && close < ema), fmt.Sprintf("RSI2 %.0f, EMA50 %.0f", rsi, ema)
}

func vwapTouch(bars []market.Bar, vwap float64) (Direction, string) {
	if math.IsNaN(vwap) {
		return None, "no VWAP"
	}
	n := len(bars)
	last := bars[n-1]
	var touched bool
	for _, b := range bars[n-vwapTouchBars:] {
		touched = touched || float64(b.Low) <= vwap && float64(b.High) >= vwap
	}
	c := float64(last.Close)
	detail := fmt.Sprintf("VWAP %.0f, close %.0f", vwap, c)
	if !touched {
		return None, detail + ", no touch"
	}
	return both(c > vwap && last.Up(), c < vwap && last.Down()), detail
}

// rsiBreak reads the early break of the RSI on the last bar.
func rsiBreak(bars []market.Bar) (Direction, string) {
	values := indicator.RSISeries(indicator.Closes(bars), 14)
	i := len(bars) - 1
	for _, d := range []Direction{Long, Short} {
		a, b, ok := lastTwoPivots(values, d, i)
		sign := float64(d)
		if !ok || sign*(values[b]-values[a]) >= 0 || sign*(values[a]-50) < rsiStrong ||
			b-a < rsiMinGap || b-a > rsiMaxGap || i-a > rsiMaxLineAge {
			continue
		}
		line := func(j int) float64 { return values[a] + (values[b]-values[a])*float64(j-a)/float64(b-a) }
		if math.IsNaN(values[i-1]) || sign*(values[i-1]-line(i-1)) > 0 || sign*(values[i]-line(i)) <= rsiClearance || sign*(values[i]-50) < 0 {
			continue
		}
		level := bars[a].High
		if d == Short {
			level = bars[a].Low
		}
		for _, bar := range bars[a:i] {
			if d == Long {
				level = max(level, bar.High)
			} else {
				level = min(level, bar.Low)
			}
		}
		if sign*float64(bars[i].Close-level) >= 0 {
			continue
		}
		return d, fmt.Sprintf("RSI %.0f broke its line %.0f, price %d short of %d", values[i], line(i), bars[i].Close, level)
	}
	return None, fmt.Sprintf("RSI %.0f, no early break", values[i])
}

// lastTwoPivots are the last two highs of the values for a long, or lows for
// a short, each known rsiPivotBars after it, by the bar i.
func lastTwoPivots(values []float64, d Direction, i int) (int, int, bool) {
	var found []int
	for p := rsiPivotBars; p+rsiPivotBars <= i && p < len(values)-rsiPivotBars; p++ {
		if math.IsNaN(values[p]) {
			continue
		}
		pivot := true
		for j := p - rsiPivotBars; j <= p+rsiPivotBars && pivot; j++ {
			switch {
			case math.IsNaN(values[j]):
				pivot = false
			case j < p:
				pivot = float64(d)*(values[p]-values[j]) > 0
			case j > p:
				pivot = float64(d)*(values[p]-values[j]) >= 0
			}
		}
		if pivot {
			found = append(found, p)
		}
	}
	if len(found) < 2 {
		return 0, 0, false
	}
	return found[len(found)-2], found[len(found)-1], true
}
