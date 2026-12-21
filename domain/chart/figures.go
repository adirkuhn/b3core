package chart

import "math"

// FigureKind names a chart figure.
type FigureKind string

// The figures that are recognised.
const (
	HeadAndShoulders        FigureKind = "head_and_shoulders"
	InverseHeadAndShoulders FigureKind = "inverse_head_and_shoulders"
	BullFlag                FigureKind = "bull_flag"
	BearFlag                FigureKind = "bear_flag"
	AscendingTriangle       FigureKind = "ascending_triangle"
	DescendingTriangle      FigureKind = "descending_triangle"
	SymmetricalTriangle     FigureKind = "symmetrical_triangle"
	Rectangle               FigureKind = "rectangle"
	DoubleTop               FigureKind = "double_top"
	DoubleBottom            FigureKind = "double_bottom"
)

// Figure is a shape drawn by the swing points of a chart.
type Figure struct {
	Kind FigureKind
	// Points are the swing points that form it, in order.
	Points []Point
	// Line is the line whose break confirms the figure, such as the neckline,
	// carried on to the last session.
	Line Line
	// Other is the opposite side of a triangle, a rectangle or a flag.
	Other *Line
	// Direction is where the figure points. A symmetrical triangle or a
	// rectangle has none until the price breaks out of it.
	Direction Direction
	// Broken is true when the last close is beyond Line.
	Broken bool
	// Target is the measured move from Line, nil without a direction.
	Target *float64
}

const (
	// poleBars is the longest a flagpole may take.
	poleBars = 15
	// poleHeight is the shortest flagpole, in tolerances.
	poleHeight = 4
	// flagBars is the longest a flag may last after its pole.
	flagBars = 20
	// recentPivots is how near the end of the swing points a figure must end.
	recentPivots = 2
)

// FigureOf finds the most telling figure that ends on one of the last two swing
// points. Prices closer than tolerance count as equal. Figures of more points
// come first: a head and shoulders, then a flag, a triangle or a rectangle, and
// last a double top or bottom.
func FigureOf(bars []Bar, pivots []Pivot, tolerance float64) *Figure {
	swings := alternate(pivots)
	for end := len(swings); end > max(0, len(swings)-recentPivots); end-- {
		for _, find := range []func([]Bar, []Pivot, float64) *Figure{headAndShoulders, flag, triangle, double} {
			if f := find(bars, swings[:end], tolerance); f != nil {
				return f
			}
		}
	}
	return nil
}

// alternate keeps the most extreme of swing points of one kind in a row, so
// that highs and lows take turns.
func alternate(pivots []Pivot) []Pivot {
	var out []Pivot
	for _, p := range pivots {
		if n := len(out); n > 0 && out[n-1].Kind == p.Kind {
			if (p.Kind == SwingHigh) == (p.Price > out[n-1].Price) {
				out[n-1] = p
			}
			continue
		}
		out = append(out, p)
	}
	return out
}

// last gives the last n swing points, or nil when there are fewer.
func last(swings []Pivot, n int) []Pivot {
	if len(swings) < n {
		return nil
	}
	return swings[len(swings)-n:]
}

// valueAt is the price of the line through a and b on session i.
func valueAt(a, b Pivot, i int) float64 {
	if a.Index == b.Index {
		return a.Price
	}
	return a.Price + (b.Price-a.Price)*float64(i-a.Index)/float64(b.Index-a.Index)
}

func lineThrough(bars []Bar, a, b Pivot) Line {
	end := len(bars) - 1
	return Line{From: Point{a.Date, a.Price}, To: Point{bars[end].Date, valueAt(a, b, end)}}
}

func points(swings []Pivot) []Point {
	out := make([]Point, len(swings))
	for i, p := range swings {
		out[i] = Point{p.Date, p.Price}
	}
	return out
}

// breaks reports whether the last close, after session from, is above the line
// through a and b when up is true, or below it otherwise. A close that went
// beyond and came back is a failed break, not a broken line.
func breaks(bars []Bar, a, b Pivot, from int, up bool) bool {
	end := len(bars) - 1
	if end <= from {
		return false
	}
	v := valueAt(a, b, end)
	return (up && bars[end].Close > v) || (!up && bars[end].Close < v)
}

// finish fills in the break and the target of a figure with a direction. The
// target is the height moved from the line on the last session, left out when
// it would not be a price.
func finish(f *Figure, bars []Bar, a, b Pivot, from int, height float64) *Figure {
	up := f.Direction == Bullish
	f.Broken = breaks(bars, a, b, from, up)
	move := height
	if !up {
		move = -height
	}
	if target := f.Line.To.Price + move; target > 0 {
		f.Target = &target
	}
	return f
}

func headAndShoulders(bars []Bar, swings []Pivot, tolerance float64) *Figure {
	s := last(swings, 5)
	if s == nil {
		return nil
	}
	top := s[0].Kind == SwingHigh
	// For the inverse figure, mirror the prices so that the same test applies.
	m := func(p Pivot) float64 {
		if top {
			return p.Price
		}
		return -p.Price
	}
	left, head, right := m(s[0]), m(s[2]), m(s[4])
	if head <= max(left, right)+tolerance || math.Abs(left-right) > 2*tolerance {
		return nil
	}
	f := &Figure{Kind: HeadAndShoulders, Points: points(s), Line: lineThrough(bars, s[1], s[3]), Direction: Bearish}
	if !top {
		f.Kind, f.Direction = InverseHeadAndShoulders, Bullish
	}
	return finish(f, bars, s[1], s[3], s[4].Index, math.Abs(s[2].Price-valueAt(s[1], s[3], s[2].Index)))
}

// flag finds a pole of at most 15 sessions followed by at least two swing
// points that stay in the half of the pole nearest its end.
func flag(bars []Bar, swings []Pivot, tolerance float64) *Figure {
	for start := len(swings) - 4; start >= 0; start-- {
		base, tip, rest := swings[start], swings[start+1], swings[start+2:]
		bull := base.Kind == SwingLow
		height := math.Abs(tip.Price - base.Price)
		if tip.Index-base.Index > poleBars || height < poleHeight*tolerance || rest[len(rest)-1].Index-tip.Index > flagBars {
			continue
		}
		inside := true
		for _, p := range rest {
			if bull {
				inside = inside && p.Price >= tip.Price-height/2 && p.Price <= tip.Price
			} else {
				inside = inside && p.Price <= tip.Price+height/2 && p.Price >= tip.Price
			}
		}
		if !inside {
			continue
		}
		// The confirming side runs through the tip and the last swing point of
		// its kind; the other side through the swing points of the other kind.
		near, far := lastOfKind(rest, tip.Kind), kindOf(rest, base.Kind)
		f := &Figure{Kind: BullFlag, Points: points(swings[start:]), Line: lineThrough(bars, tip, near), Direction: Bullish}
		if !bull {
			f.Kind, f.Direction = BearFlag, Bearish
		}
		if len(far) > 0 {
			f.Other = new(lineThrough(bars, far[0], far[len(far)-1]))
		}
		return finish(f, bars, tip, near, swings[len(swings)-1].Index, height)
	}
	return nil
}

func kindOf(swings []Pivot, kind PivotKind) []Pivot {
	var out []Pivot
	for _, p := range swings {
		if p.Kind == kind {
			out = append(out, p)
		}
	}
	return out
}

func lastOfKind(swings []Pivot, kind PivotKind) Pivot {
	found := kindOf(swings, kind)
	return found[len(found)-1]
}

// triangle reads the last two highs and lows. Flat highs over rising lows make
// an ascending triangle, falling highs over flat lows a descending one, falling
// highs over rising lows a symmetrical one, and flat sides a rectangle.
func triangle(bars []Bar, swings []Pivot, tolerance float64) *Figure {
	s := last(swings, 4)
	if s == nil {
		return nil
	}
	highs, lows := kindOf(s, SwingHigh), kindOf(s, SwingLow)
	h1, h2, l1, l2 := highs[0], highs[1], lows[0], lows[1]
	slope := func(a, b Pivot) int {
		if math.Abs(b.Price-a.Price) <= tolerance {
			return 0
		}
		return sign(b.Price - a.Price)
	}
	f := &Figure{Points: points(s)}
	upper, lower := lineThrough(bars, h1, h2), lineThrough(bars, l1, l2)
	// Sides that met before the last session no longer hold the price.
	if upper.To.Price <= lower.To.Price {
		return nil
	}
	switch hs, ls := slope(h1, h2), slope(l1, l2); {
	case hs == 0 && ls > 0:
		f.Kind, f.Direction = AscendingTriangle, Bullish
	case hs < 0 && ls == 0:
		f.Kind, f.Direction = DescendingTriangle, Bearish
	case hs < 0 && ls > 0:
		f.Kind = SymmetricalTriangle
	case hs == 0 && ls == 0:
		f.Kind = Rectangle
	default:
		return nil
	}
	height, end := math.Abs(s[1].Price-s[0].Price), s[3].Index
	if f.Direction == "" {
		switch {
		case breaks(bars, h1, h2, end, true):
			f.Direction = Bullish
		case breaks(bars, l1, l2, end, false):
			f.Direction = Bearish
		default:
			f.Line, f.Other = upper, &lower
			return f
		}
	}
	if f.Direction == Bullish {
		f.Line, f.Other = upper, &lower
		return finish(f, bars, h1, h2, end, height)
	}
	f.Line, f.Other = lower, &upper
	return finish(f, bars, l1, l2, end, height)
}

// double finds two tops, or two bottoms, closer than tolerance with a swing
// between them that is at least two tolerances away.
func double(bars []Bar, swings []Pivot, tolerance float64) *Figure {
	s := last(swings, 3)
	if s == nil || math.Abs(s[0].Price-s[2].Price) > tolerance {
		return nil
	}
	top := s[0].Kind == SwingHigh
	extreme, neck := max(s[0].Price, s[2].Price), s[1]
	f := &Figure{Kind: DoubleTop, Points: points(s), Line: lineThrough(bars, neck, neck), Direction: Bearish}
	if !top {
		extreme = min(s[0].Price, s[2].Price)
		f.Kind, f.Direction = DoubleBottom, Bullish
	}
	if math.Abs(extreme-neck.Price) < 2*tolerance {
		return nil
	}
	return finish(f, bars, neck, neck, s[2].Index, math.Abs(extreme-neck.Price))
}
