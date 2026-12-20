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
}

const (
	period          = 14 // of RSI, ATR and ADX, as Wilder proposed
	bollingerPeriod = 20
	bollingerWidth  = 2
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
	return i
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
