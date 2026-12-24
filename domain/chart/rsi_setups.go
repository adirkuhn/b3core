package chart

import (
	"math"
	"time"
)

const (
	// minPivotGap and maxPivotGap are how many sessions apart two swings may
	// be to make a line or a divergence.
	minPivotGap = 5
	maxPivotGap = 60
	// maxLineAge is how many sessions an RSI line is followed from its first swing.
	maxLineAge = 120
	// rsiClearance is how many points the RSI must clear a line or differ
	// between two swings by, so that a flat RSI does not count.
	rsiClearance = 1
	// setupConfirmBars is how many sessions after a setup a close beyond its
	// level confirms it.
	setupConfirmBars = 10
	// rsiMiddle splits a bearish divergence, from highs above it, from a
	// bullish one, from lows below it.
	rsiMiddle = 50
	// rsiStrong is how far from the middle the first swing of an RSI line
	// must be: a line from a high of 60 or more, or a low of 40 or less.
	rsiStrong = 10
)

// rsiSeries is the RSI of each session, NaN until there are enough sessions.
// Its last value is the RSI of the indicators.
func rsiSeries(bars []Bar) []float64 {
	out := make([]float64, len(bars))
	for i := range out {
		out[i] = math.NaN()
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
		if i < period {
			continue
		}
		out[i] = 50
		if gain+loss != 0 {
			out[i] = 100 * gain / (gain + loss)
		}
	}
	return out
}

// valuePivots finds the swing highs and lows of a series, as Pivots does for
// prices. Sessions without a value are skipped.
func valuePivots(bars []Bar, values []float64, k int) []Pivot {
	var out []Pivot
	for i := k; i < len(values)-k; i++ {
		high, low := !math.IsNaN(values[i]), !math.IsNaN(values[i])
		for j := i - k; j <= i+k && (high || low); j++ {
			switch {
			case math.IsNaN(values[j]):
				high, low = false, false
			case j < i:
				high = high && values[i] > values[j]
				low = low && values[i] < values[j]
			case j > i:
				high = high && values[i] >= values[j]
				low = low && values[i] <= values[j]
			}
		}
		if high {
			out = append(out, Pivot{i, bars[i].Date, values[i], SwingHigh})
		}
		if low {
			out = append(out, Pivot{i, bars[i].Date, values[i], SwingLow})
		}
	}
	return out
}

// lastKnownTwo returns the last two swings of a kind that are known at session i,
// that is, with PivotBars sessions after them.
func lastKnownTwo(pivots []Pivot, kind PivotKind, i int) (Pivot, Pivot, bool) {
	var found []Pivot
	for _, p := range pivots {
		if p.Kind == kind && p.Index+PivotBars <= i {
			found = append(found, p)
		}
	}
	if len(found) < 2 {
		return Pivot{}, Pivot{}, false
	}
	return found[len(found)-2], found[len(found)-1], true
}

// confirmed tells whether a close beyond the level follows within
// setupConfirmBars sessions of session i, and in which session.
func confirmed(bars []Bar, i int, level float64, up bool) (SetupStatus, *time.Time) {
	for j := i + 1; j < len(bars) && j <= i+setupConfirmBars; j++ {
		if up && bars[j].Close > level || !up && bars[j].Close < level {
			return SetupConfirmed, new(bars[j].Date)
		}
	}
	return SetupPending, nil
}

// RSIBreakouts returns the early breakouts of the RSI over the bars, oldest
// first.
func RSIBreakouts(bars []Bar) []Setup {
	return earlyBreakouts(bars, rsiSeries(bars))
}

// earlyBreakouts finds the sessions where the RSI broke the line of its last
// two falling highs, or rising lows, while the close was still short of the
// highest high, or lowest low, since the first of them: the IFR breaks
// before the price does.
func earlyBreakouts(bars []Bar, values []float64) []Setup {
	pivots := valuePivots(bars, values, PivotBars)
	var out []Setup
	fired := map[[2]int]bool{}
	for i := 1; i < len(bars); i++ {
		for _, up := range []bool{true, false} {
			kind, sign := SwingHigh, 1.0
			if !up {
				kind, sign = SwingLow, -1
			}
			a, b, ok := lastKnownTwo(pivots, kind, i)
			if !ok || fired[[2]int{a.Index, b.Index}] || sign*(b.Price-a.Price) >= 0 || sign*(a.Price-rsiMiddle) < rsiStrong ||
				b.Index-a.Index < minPivotGap || b.Index-a.Index > maxPivotGap || i-a.Index > maxLineAge {
				continue
			}
			line := func(j int) float64 {
				return a.Price + (b.Price-a.Price)*float64(j-a.Index)/float64(b.Index-a.Index)
			}
			if math.IsNaN(values[i-1]) || sign*(values[i-1]-line(i-1)) > 0 || sign*(values[i]-line(i)) <= rsiClearance ||
				sign*(values[i]-rsiMiddle) < 0 {
				continue
			}
			fired[[2]int{a.Index, b.Index}] = true
			level := bars[a.Index].High
			if !up {
				level = bars[a.Index].Low
			}
			for _, bar := range bars[a.Index:i] {
				if up {
					level = max(level, bar.High)
				} else {
					level = min(level, bar.Low)
				}
			}
			if sign*(bars[i].Close-level) >= 0 {
				continue
			}
			direction := Bullish
			if !up {
				direction = Bearish
			}
			status, on := confirmed(bars, i, level, up)
			out = append(out, Setup{Name: RSIEarlyBreakout, Direction: direction, Date: bars[i].Date,
				Level: new(level), Status: status, ConfirmedOn: on,
				Line: &Line{From: Point{a.Date, a.Price}, To: Point{bars[i].Date, line(i)}}})
		}
	}
	return out
}

// divergences finds a higher swing high of the price with a lower RSI, from
// above its middle, and a lower swing low with a higher RSI, from below it.
// Each is known PivotBars sessions after the second swing. Its level is the
// extreme of the price between the two swings, whose break confirms the turn.
func divergences(bars []Bar, values []float64) []Setup {
	pivots := Pivots(bars, PivotBars)
	var out []Setup
	for _, kind := range []PivotKind{SwingHigh, SwingLow} {
		swings := kindOf(pivots, kind)
		for n := 1; n < len(swings); n++ {
			a, b := swings[n-1], swings[n]
			d := b.Index + PivotBars
			if d >= len(bars) || b.Index-a.Index < minPivotGap || b.Index-a.Index > maxPivotGap {
				continue
			}
			ra, rb := values[a.Index], values[b.Index]
			if math.IsNaN(ra) || math.IsNaN(rb) {
				continue
			}
			bearish := kind == SwingHigh
			if bearish && !(b.Price > a.Price && rb < ra-rsiClearance && ra > rsiMiddle) ||
				!bearish && !(b.Price < a.Price && rb > ra+rsiClearance && ra < rsiMiddle) {
				continue
			}
			level := bars[a.Index].Low
			if !bearish {
				level = bars[a.Index].High
			}
			for _, bar := range bars[a.Index : b.Index+1] {
				if bearish {
					level = min(level, bar.Low)
				} else {
					level = max(level, bar.High)
				}
			}
			if bearish && bars[d].Close <= level || !bearish && bars[d].Close >= level {
				continue
			}
			direction := Bearish
			if !bearish {
				direction = Bullish
			}
			status, on := confirmed(bars, d, level, !bearish)
			out = append(out, Setup{Name: RSIDivergence, Direction: direction, Date: bars[d].Date,
				Level: new(level), Status: status, ConfirmedOn: on,
				Line: &Line{From: Point{a.Date, ra}, To: Point{b.Date, rb}}})
		}
	}
	return out
}
