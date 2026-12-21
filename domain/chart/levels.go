package chart

import "time"

// PivotKind tells a swing high from a swing low.
type PivotKind string

// The kinds of pivot.
const (
	SwingHigh PivotKind = "high"
	SwingLow  PivotKind = "low"
)

// Pivot is a session whose high or low is the extreme of the sessions around it.
type Pivot struct {
	Index int
	Date  time.Time
	Price float64
	Kind  PivotKind
}

// PivotBars is how many sessions on each side a daily pivot must beat.
const PivotBars = 5

// Pivots finds the swing highs and lows that beat k bars on each side. Of equal
// extremes only the first counts, so that a flat top is one pivot.
func Pivots(bars []Bar, k int) []Pivot {
	var out []Pivot
	for i := k; i < len(bars)-k; i++ {
		high, low := true, true
		for j := i - k; j <= i+k; j++ {
			switch {
			case j < i:
				high = high && bars[i].High > bars[j].High
				low = low && bars[i].Low < bars[j].Low
			case j > i:
				high = high && bars[i].High >= bars[j].High
				low = low && bars[i].Low <= bars[j].Low
			}
		}
		if high {
			out = append(out, Pivot{i, bars[i].Date, bars[i].High, SwingHigh})
		}
		if low {
			out = append(out, Pivot{i, bars[i].Date, bars[i].Low, SwingLow})
		}
	}
	return out
}

// Pattern is a candle pattern on one session.
type Pattern struct {
	Index  int
	Date   time.Time
	Candle Candle
}

// Patterns are the candle patterns that may start a reversal: those on a swing
// point or next to it, and the one of the last session.
func Patterns(bars []Bar, pivots []Pivot) []Pattern {
	near := map[int]bool{}
	for _, p := range pivots {
		near[p.Index-1], near[p.Index], near[p.Index+1] = true, true, true
	}
	var out []Pattern
	for i := 1; i < len(bars); i++ {
		if !near[i] && i != len(bars)-1 {
			continue
		}
		if c := CandleOf(bars[i-1], bars[i]); c != NoCandle {
			out = append(out, Pattern{i, bars[i].Date, c})
		}
	}
	return out
}

// Point is a price on a session.
type Point struct {
	Date  time.Time
	Price float64
}

// Line runs between two points.
type Line struct {
	From, To Point
}

// TrendLine joins the last two swing highs of a falling chart, when the second
// is lower, or the last two swing lows of a rising one, when the second is
// higher. It runs on to the last session.
func TrendLine(bars []Bar, pivots []Pivot, r Regime) (Line, bool) {
	switch r {
	case Downtrend, BearishReversal:
		return trendLine(bars, pivots, true)
	case Uptrend, BullishReversal:
		return trendLine(bars, pivots, false)
	default:
		return Line{}, false
	}
}

func trendLine(bars []Bar, pivots []Pivot, falling bool) (Line, bool) {
	kind := SwingLow
	if falling {
		kind = SwingHigh
	}
	var last []Pivot
	for _, p := range pivots {
		if p.Kind == kind {
			last = append(last, p)
		}
	}
	if len(last) < 2 {
		return Line{}, false
	}
	a, b := last[len(last)-2], last[len(last)-1]
	if falling != (b.Price < a.Price) || a.Price == b.Price {
		return Line{}, false
	}
	slope := (b.Price - a.Price) / float64(b.Index-a.Index)
	end := len(bars) - 1
	return Line{From: Point{a.Date, a.Price}, To: Point{bars[end].Date, a.Price + slope*float64(end-a.Index)}}, true
}
