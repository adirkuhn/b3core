package signal

import (
	"fmt"
	"math"

	"github.com/adirkuhn/b3core/tools/winbot/domain/indicator"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// Pullback: the frame was trending, came back to its EMA 21 in the last bars
// and the last bar turned the way of the trend, closing beyond the high, or
// low, of the bar before it. It enters on the turn instead of the run.
const Pullback Check = "pullback"

// pullbackBars is how many bars before the last a pullback may touch the EMA 21.
const pullbackBars = 5

func pullback(bars []market.Bar) (Direction, string) {
	n := len(bars)
	if n < pullbackBars+23 {
		return None, "too few bars"
	}
	closes := indicator.Closes(bars)
	fast, slow := indicator.EMA(closes, 9), indicator.EMA(closes, 21)
	before := n - 2 - pullbackBars
	last, prev := bars[n-1], bars[n-2]
	var touchedUp, touchedDown bool
	for i := before + 1; i < n-1; i++ {
		touchedUp = touchedUp || float64(bars[i].Low) <= slow[i]
		touchedDown = touchedDown || float64(bars[i].High) >= slow[i]
	}
	detail := fmt.Sprintf("EMA21 %.0f, close %.0f", slow[n-1], float64(last.Close))
	up := fast[before] > slow[before] && touchedUp
	down := fast[before] < slow[before] && touchedDown
	if !up && !down {
		return None, fmt.Sprintf("no pullback to the EMA21 in the last %d bars (%s)", pullbackBars, detail)
	}
	return both(up && last.Up() && last.Close > prev.High, down && last.Down() && last.Close < prev.Low), detail
}

// Stretch keeps the bot out of a move that has run: a price too far from the
// VWAP of the session, in ATRs of the 5-minute bars, or an RSI of the minute
// bars at its limit. A zero limit is off.
type Stretch struct {
	// MaxVWAPATR is how many ATRs of the 5-minute bars the price may be from
	// the VWAP the way of the trade.
	MaxVWAPATR float64
	// RSILimit is the highest RSI 14 of the minute bars for a long; a short
	// takes 100 less it as its lowest.
	RSILimit float64
	// EdgeATR is how many ATRs of the 5-minute bars a buy must be under the
	// top, and a sell over the bottom: the high and low of the last EdgeBars
	// 5-minute bars, or of the session when EdgeBars is 0.
	EdgeATR  float64
	EdgeBars int
}

// Stretched tells whether a trade of the direction would enter a move that
// has run, and why.
func (s Stretch) Stretched(in Input, d Direction) (bool, string) {
	sign := float64(d)
	m1 := in.Bars[market.M1]
	if len(m1) == 0 || d == None {
		return false, ""
	}
	last := float64(m1[len(m1)-1].Close)
	if s.MaxVWAPATR > 0 {
		vwap, atr := indicator.VWAP(in.Session), indicator.ATR(in.Bars[market.M5], 14)
		if !math.IsNaN(vwap) && atr > 0 {
			if far := sign * (last - vwap) / atr; far > s.MaxVWAPATR {
				return true, fmt.Sprintf("stretched: %.1f ATRs of 5m from the VWAP %.0f, over %.1f", far, vwap, s.MaxVWAPATR)
			}
		}
	}
	if s.EdgeATR > 0 {
		if near, why := s.atTheEdge(in, d, last); near {
			return true, why
		}
	}
	if s.RSILimit > 0 {
		rsi := indicator.RSI(indicator.Closes(m1), 14)
		if d == Long && rsi > s.RSILimit || d == Short && rsi < 100-s.RSILimit {
			return true, fmt.Sprintf("stretched: RSI of 1m %.1f past its limit", rsi)
		}
	}
	return false, ""
}

// atTheEdge tells whether a buy is near the top or a sell near the bottom.
func (s Stretch) atTheEdge(in Input, d Direction, last float64) (bool, string) {
	m5 := in.Bars[market.M5]
	atr := indicator.ATR(m5, 14)
	bars := in.Session
	if s.EdgeBars > 0 {
		bars = m5[max(0, len(m5)-s.EdgeBars):]
	}
	if atr <= 0 || len(bars) == 0 {
		return false, ""
	}
	top, bottom := bars[0].High, bars[0].Low
	for _, b := range bars {
		top, bottom = max(top, b.High), min(bottom, b.Low)
	}
	if d == Long {
		if room := (float64(top) - last) / atr; room < s.EdgeATR {
			return true, fmt.Sprintf("stretched: a buy %.1f ATRs of 5m under the top %d, under %.1f", room, top, s.EdgeATR)
		}
		return false, ""
	}
	if room := (last - float64(bottom)) / atr; room < s.EdgeATR {
		return true, fmt.Sprintf("stretched: a sell %.1f ATRs of 5m over the bottom %d, under %.1f", room, bottom, s.EdgeATR)
	}
	return false, ""
}
