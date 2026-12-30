// Package indicator computes the technical readings of a series of bars.
// Readings are float64, since they are not money; a value is NaN when the
// series is too short.
package indicator

import (
	"math"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// Closes lists the closes of the bars.
func Closes(bars []market.Bar) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		out[i] = float64(b.Close)
	}
	return out
}

// EMA is the exponential average of n values at each position, seeded with
// the mean of the first n.
func EMA(values []float64, n int) []float64 {
	out := make([]float64, len(values))
	for i := range out {
		out[i] = math.NaN()
	}
	if n <= 0 || len(values) < n {
		return out
	}
	sum := 0.0
	for _, v := range values[:n] {
		sum += v
	}
	out[n-1] = sum / float64(n)
	k := 2 / float64(n+1)
	for i := n; i < len(values); i++ {
		out[i] = values[i]*k + out[i-1]*(1-k)
	}
	return out
}

// Last is the last value of a series, NaN when it is empty.
func Last(values []float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	return values[len(values)-1]
}

// RSI is the relative strength of the last value over n moves, smoothed as
// Wilder proposed.
func RSI(values []float64, n int) float64 {
	if n <= 0 || len(values) <= n {
		return math.NaN()
	}
	var gain, loss float64
	for i := 1; i <= n; i++ {
		gain, loss = gain+math.Max(values[i]-values[i-1], 0), loss+math.Max(values[i-1]-values[i], 0)
	}
	gain, loss = gain/float64(n), loss/float64(n)
	for i := n + 1; i < len(values); i++ {
		gain = (gain*float64(n-1) + math.Max(values[i]-values[i-1], 0)) / float64(n)
		loss = (loss*float64(n-1) + math.Max(values[i-1]-values[i], 0)) / float64(n)
	}
	if loss == 0 {
		if gain == 0 {
			return 50
		}
		return 100
	}
	return 100 - 100/(1+gain/loss)
}

// RSISeries is the RSI at each value, NaN until n moves are known.
func RSISeries(values []float64, n int) []float64 {
	out := make([]float64, len(values))
	for i := range out {
		out[i] = math.NaN()
	}
	if n <= 0 || len(values) <= n {
		return out
	}
	var gain, loss float64
	for i := 1; i <= n; i++ {
		gain, loss = gain+math.Max(values[i]-values[i-1], 0), loss+math.Max(values[i-1]-values[i], 0)
	}
	gain, loss = gain/float64(n), loss/float64(n)
	rsi := func() float64 {
		if loss == 0 {
			if gain == 0 {
				return 50
			}
			return 100
		}
		return 100 - 100/(1+gain/loss)
	}
	out[n] = rsi()
	for i := n + 1; i < len(values); i++ {
		gain = (gain*float64(n-1) + math.Max(values[i]-values[i-1], 0)) / float64(n)
		loss = (loss*float64(n-1) + math.Max(values[i-1]-values[i], 0)) / float64(n)
		out[i] = rsi()
	}
	return out
}

// MACDReading is the EMA 12 less the EMA 26, its EMA 9 and their difference.
type MACDReading struct{ Line, Signal, Histogram float64 }

// Valid tells whether the series was long enough.
func (m MACDReading) Valid() bool { return !math.IsNaN(m.Signal) }

// MACD of the last value.
func MACD(values []float64) MACDReading {
	fast, slow := EMA(values, 12), EMA(values, 26)
	var line []float64
	for i := range values {
		if !math.IsNaN(slow[i]) {
			line = append(line, fast[i]-slow[i])
		}
	}
	signal := Last(EMA(line, 9))
	m := MACDReading{Line: Last(line), Signal: signal}
	if math.IsNaN(signal) {
		m.Line = math.NaN()
	}
	m.Histogram = m.Line - m.Signal
	return m
}

// ATR is the average true range of the last n bars, smoothed as Wilder
// proposed.
func ATR(bars []market.Bar, n int) float64 {
	if n <= 0 || len(bars) <= n {
		return math.NaN()
	}
	ranges := make([]float64, 0, len(bars)-1)
	for i := 1; i < len(bars); i++ {
		prev, b := bars[i-1], bars[i]
		ranges = append(ranges, float64(max(b.High, prev.Close)-min(b.Low, prev.Close)))
	}
	atr := 0.0
	for _, r := range ranges[:n] {
		atr += r
	}
	atr /= float64(n)
	for _, r := range ranges[n:] {
		atr = (atr*float64(n-1) + r) / float64(n)
	}
	return atr
}

// VWAP is the average typical price of the bars weighted by their volume.
// Give it the bars of the session.
func VWAP(bars []market.Bar) float64 {
	var sum, volume float64
	for _, b := range bars {
		typical := float64(b.High+b.Low+b.Close) / 3
		sum += typical * float64(b.Volume)
		volume += float64(b.Volume)
	}
	if volume == 0 {
		return math.NaN()
	}
	return sum / volume
}

// Swing is a high or low that k bars on each side do not pass.
type Swing struct {
	Index int
	Price market.Points
}

// Swings finds the swing highs and lows of the bars, the oldest first.
func Swings(bars []market.Bar, k int) (highs, lows []Swing) {
	for i := k; i < len(bars)-k; i++ {
		isHigh, isLow := true, true
		for j := i - k; j <= i+k; j++ {
			if j == i {
				continue
			}
			isHigh = isHigh && bars[j].High < bars[i].High
			isLow = isLow && bars[j].Low > bars[i].Low
		}
		if isHigh {
			highs = append(highs, Swing{Index: i, Price: bars[i].High})
		}
		if isLow {
			lows = append(lows, Swing{Index: i, Price: bars[i].Low})
		}
	}
	return highs, lows
}
