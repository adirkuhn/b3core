// Package chart analyses daily price bars.
package chart

import (
	"math"
	"time"
)

// Bar is the trading of one session.
type Bar struct {
	Date   time.Time
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume float64
	// Distribution is a number that the exchange raises when the share goes
	// without a right, such as a dividend or a split.
	Distribution int
}

// Indicators of the last session. A value is nil when the history is too short.
type Indicators struct {
	SMA20          *float64
	SMA50          *float64
	SMA200         *float64
	RSI            *float64
	ATR            *float64
	ADX            *float64
	PlusDI         *float64
	MinusDI        *float64
	BollingerUpper *float64
	BollingerLower *float64
	EMA9           *float64
	EMA21          *float64
	// MACD is the EMA 12 less the EMA 26, and its signal is the EMA 9 of it.
	MACD       *float64
	MACDSignal *float64
	// StochasticK places the close in the range of 14 sessions, from 0 to 100.
	// StochasticD is its average of 3 sessions.
	StochasticK *float64
	StochasticD *float64
	// OBV adds the volume of the sessions that closed up and takes away that of
	// those that closed down.
	OBV           *float64
	Volume        *float64
	VolumeAverage *float64
}

const (
	period          = 14 // of RSI, ATR and ADX, as Wilder proposed
	bollingerPeriod = 20
	bollingerWidth  = 2
	macdFast        = 12
	macdSlow        = 26
	macdSignal      = 9
	stochasticBars  = 14
	stochasticD     = 3
	volumeBars      = 20
)

// Indicate calculates all indicators.
func Indicate(bars []Bar) Indicators {
	var i Indicators
	i.SMA20, i.SMA50, i.SMA200 = sma(bars, 20), sma(bars, 50), sma(bars, 200)
	i.RSI = rsi(bars)
	i.ATR, i.ADX, i.PlusDI, i.MinusDI = directional(bars)
	if i.SMA20 != nil {
		var squares float64
		for _, b := range bars[len(bars)-bollingerPeriod:] {
			squares += (b.Close - *i.SMA20) * (b.Close - *i.SMA20)
		}
		width := bollingerWidth * math.Sqrt(squares/bollingerPeriod)
		i.BollingerUpper, i.BollingerLower = new(*i.SMA20+width), new(*i.SMA20-width)
	}
	i.EMA9, i.EMA21 = EMA(bars, 9), EMA(bars, 21)
	if line, signal := macd(bars); len(signal) > 0 {
		i.MACD, i.MACDSignal = new(line[len(line)-1]), new(signal[len(signal)-1])
	}
	if k := stochastic(bars); len(k) >= stochasticD {
		i.StochasticK, i.StochasticD = new(k[len(k)-1]), new(mean(k[len(k)-stochasticD:]))
	}
	if len(bars) > 0 && traded(bars) {
		obv := onBalance(bars)
		i.OBV, i.Volume = new(obv[len(obv)-1]), new(bars[len(bars)-1].Volume)
		if len(bars) >= volumeBars {
			var sum float64
			for _, b := range bars[len(bars)-volumeBars:] {
				sum += b.Volume
			}
			i.VolumeAverage = new(sum / volumeBars)
		}
	}
	return i
}

// emaOf is the exponential average of the values, from the n-th value on. It
// starts at the simple average of the first n.
func emaOf(values []float64, n int) []float64 {
	if len(values) < n {
		return nil
	}
	out := make([]float64, 0, len(values)-n+1)
	value := mean(values[:n])
	out = append(out, value)
	k := 2 / float64(n+1)
	for _, v := range values[n:] {
		value += k * (v - value)
		out = append(out, value)
	}
	return out
}

func mean(values []float64) float64 {
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func closes(bars []Bar) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		out[i] = b.Close
	}
	return out
}

// macd gives the MACD line and its signal, both ending on the last session.
func macd(bars []Bar) (line, signal []float64) {
	fast, slow := emaOf(closes(bars), macdFast), emaOf(closes(bars), macdSlow)
	if slow == nil {
		return nil, nil
	}
	line = make([]float64, len(slow))
	for k := range slow {
		line[k] = fast[k+macdSlow-macdFast] - slow[k]
	}
	signal = emaOf(line, macdSignal)
	if signal == nil {
		return nil, nil
	}
	return line[len(line)-len(signal):], signal
}

// stochastic gives the %K of every session that has 14 before it.
func stochastic(bars []Bar) []float64 {
	var out []float64
	for end := stochasticBars; end <= len(bars); end++ {
		low, high := extremes(bars[end-stochasticBars : end])
		k := 50.0
		if high > low {
			k = 100 * (bars[end-1].Close - low) / (high - low)
		}
		out = append(out, k)
	}
	return out
}

func traded(bars []Bar) bool {
	for _, b := range bars {
		if b.Volume > 0 {
			return true
		}
	}
	return false
}

// onBalance gives the OBV of every session, starting at zero.
func onBalance(bars []Bar) []float64 {
	out := make([]float64, len(bars))
	for i := 1; i < len(bars); i++ {
		out[i] = out[i-1] + float64(sign(bars[i].Close-bars[i-1].Close))*bars[i].Volume
	}
	return out
}

func sma(bars []Bar, n int) *float64 {
	if len(bars) < n {
		return nil
	}
	var sum float64
	for _, b := range bars[len(bars)-n:] {
		sum += b.Close
	}
	return new(sum / float64(n))
}

func rsi(bars []Bar) *float64 {
	if len(bars) <= period {
		return nil
	}
	var gain, loss float64
	for i := 1; i < len(bars); i++ {
		change := bars[i].Close - bars[i-1].Close
		up, down := max(change, 0), max(-change, 0)
		if i <= period {
			gain, loss = gain+up/period, loss+down/period
		} else {
			gain, loss = smooth(gain, up), smooth(loss, down)
		}
	}
	if gain+loss == 0 {
		return new(50.0)
	}
	return new(100 * gain / (gain + loss))
}

func smooth(average, next float64) float64 { return (average*(period-1) + next) / period }

func trueRange(previous, b Bar) float64 {
	return max(b.High-b.Low, math.Abs(b.High-previous.Close), math.Abs(b.Low-previous.Close))
}

func directional(bars []Bar) (atr, adx, plusDI, minusDI *float64) {
	if len(bars) <= period {
		return nil, nil, nil, nil
	}
	var tr, plus, minus, strength float64
	for i := 1; i < len(bars); i++ {
		up, down := bars[i].High-bars[i-1].High, bars[i-1].Low-bars[i].Low
		var plusMove, minusMove float64
		if up > down {
			plusMove = max(up, 0)
		} else if down > up {
			minusMove = max(down, 0)
		}
		if i <= period {
			tr += trueRange(bars[i-1], bars[i]) / period
			plus, minus = plus+plusMove/period, minus+minusMove/period
		} else {
			tr = smooth(tr, trueRange(bars[i-1], bars[i]))
			plus, minus = smooth(plus, plusMove), smooth(minus, minusMove)
		}
		var dx float64
		if plus+minus > 0 {
			dx = 100 * math.Abs(plus-minus) / (plus + minus)
		}
		switch {
		case i < period:
		case i < 2*period:
			strength += dx / period
		default:
			strength = smooth(strength, dx)
		}
	}
	atr = new(tr)
	if tr > 0 {
		plusDI, minusDI = new(100*plus/tr), new(100*minus/tr)
	}
	if len(bars) >= 2*period {
		adx = new(strength)
	}
	return atr, adx, plusDI, minusDI
}
