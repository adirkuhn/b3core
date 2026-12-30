package signal

import (
	"fmt"

	"github.com/adirkuhn/b3core/tools/winbot/domain/indicator"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// Velez: the states of the SMA 20 and the SMA 200. Out of a squeeze, the
// two close and flat with the price near them, the last bar is a bar of
// power over both, an elephant, a bottoming tail or a green that closes over
// the opens of the reds before it: a buy (position 1). Far under both, the
// price far from the SMA 20 and the SMA 20 far from the SMA 200, a hockey
// stick, the last bar is a bottoming tail or that green: a buy against the
// fall (position 3). The mirrors sell. Between the two averages, the trap
// zone, it points nowhere.
const Velez Check = "velez"

// VelezRule tunes the sign velez, its distances in ATRs of the frame: Tight
// is the most the averages and the price are apart in a squeeze; Wide the
// least the averages are apart in a hockey stick; Bars how many bars before
// the last a squeeze counts; Position the setups read, 1 or 3, or both when
// 0.
type VelezRule struct {
	Position    int
	Tight, Wide float64
	Bars        int
}

const (
	velezFast, velezSlow = 20, 200
	// velezFlat is the bars over which an average in a squeeze moves less
	// than half an ATR.
	velezFlat = 8
	// velezElephant is the least range of an elephant, in averages of the
	// ranges of the bars before it.
	velezElephant = 1.5
	// velezStretch is the least distance of the price from the SMA 20 in a
	// hockey stick, in ATRs.
	velezStretch   = 1.5
	velezRangeBars = 20
)

func (r VelezRule) withDefaults() VelezRule {
	if r.Tight <= 0 {
		r.Tight = 1
	}
	if r.Wide <= 0 {
		r.Wide = 3
	}
	if r.Bars <= 0 {
		r.Bars = 6
	}
	return r
}

func velez(bars []market.Bar, closes []float64, rule VelezRule) (Direction, string) {
	rule = rule.withDefaults()
	n := len(bars)
	if n < velezSlow+velezFlat+rule.Bars+1 {
		return None, "too little history for the SMA 200"
	}
	atr := indicator.ATR(bars, 14)
	if atr <= 0 {
		return None, "no ATR"
	}
	fast := func(i int) float64 { return mean(closes[i-velezFast+1 : i+1]) }
	slow := func(i int) float64 { return mean(closes[i-velezSlow+1 : i+1]) }
	last := bars[n-1]
	f, s := fast(n-1), slow(n-1)
	detail := fmt.Sprintf("SMA20 %.0f, SMA200 %.0f, ATR %.0f", f, s, atr)
	if rule.Position != 3 && squeezed(rule, closes, fast, slow, atr, n) {
		close := float64(last.Close)
		switch {
		case close > max(f, s) && (elephant(bars, Long) || tail(last, Long) || colourChange(bars, Long)):
			return Long, detail + ", out of a squeeze"
		case close < min(f, s) && (elephant(bars, Short) || tail(last, Short) || colourChange(bars, Short)):
			return Short, detail + ", out of a squeeze"
		}
	}
	if rule.Position != 1 {
		prev := bars[n-2]
		pf, ps := fast(n-2), slow(n-2)
		switch {
		case ps-pf >= rule.Wide*atr && pf-float64(prev.Low) >= velezStretch*atr && (tail(last, Long) || colourChange(bars, Long)):
			return Long, detail + ", turn of a hockey stick"
		case pf-ps >= rule.Wide*atr && float64(prev.High)-pf >= velezStretch*atr && (tail(last, Short) || colourChange(bars, Short)):
			return Short, detail + ", turn of a hockey stick"
		}
	}
	return None, detail
}

// squeezed tells whether a bar of the rule's bars before the last was in a
// squeeze: the averages and the close within Tight ATRs, and both flat.
func squeezed(rule VelezRule, closes []float64, fast, slow func(int) float64, atr float64, n int) bool {
	for i := n - 1 - rule.Bars; i <= n-2; i++ {
		f, s := fast(i), slow(i)
		if abs(f-s) <= rule.Tight*atr && abs(closes[i]-f) <= rule.Tight*atr &&
			abs(f-fast(i-velezFlat)) <= atr/2 && abs(s-slow(i-velezFlat)) <= atr/2 {
			return true
		}
	}
	return false
}

// elephant: the last bar is of the way, its range at least velezElephant
// times the average range of the bars before it, and it closed in its third
// of the way.
func elephant(bars []market.Bar, d Direction) bool {
	n := len(bars)
	last := bars[n-1]
	var sum market.Points
	for _, b := range bars[n-1-velezRangeBars : n-1] {
		sum += b.High - b.Low
	}
	average := float64(sum) / velezRangeBars
	size := float64(last.High - last.Low)
	if size < velezElephant*average || size <= 0 {
		return false
	}
	if d == Long {
		return last.Up() && float64(last.Close-last.Low) >= size*2/3
	}
	return last.Down() && float64(last.High-last.Close) >= size*2/3
}

// tail: the wick against the way is at least twice the body, and the bar
// closed in its third of the way.
func tail(b market.Bar, d Direction) bool {
	size := b.High - b.Low
	if size <= 0 {
		return false
	}
	body := b.Close - b.Open
	if body < 0 {
		body = -body
	}
	if d == Long {
		wick := min(b.Open, b.Close) - b.Low
		return wick >= 2*body && float64(b.Close-b.Low) >= float64(size)*2/3
	}
	wick := b.High - max(b.Open, b.Close)
	return wick >= 2*body && float64(b.High-b.Close) >= float64(size)*2/3
}

// colourChange: the last bar is of the way and closed past the opens of all
// the bars against it right before it, at least one.
func colourChange(bars []market.Bar, d Direction) bool {
	n := len(bars)
	last := bars[n-1]
	if (d == Long && !last.Up()) || (d == Short && !last.Down()) {
		return false
	}
	against := 0
	for i := n - 2; i >= 0; i-- {
		b := bars[i]
		if (d == Long && !b.Down()) || (d == Short && !b.Up()) {
			break
		}
		if (d == Long && last.Close <= b.Open) || (d == Short && last.Close >= b.Open) {
			return false
		}
		against++
	}
	return against > 0
}

func mean(values []float64) float64 {
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
