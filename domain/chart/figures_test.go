package chart_test

import (
	"math/rand/v2"
	"testing"

	"github.com/adirkuhn/b3core/domain/chart"
)

// path draws closes in straight legs of 6 sessions between the turns, so that
// each turn is a swing point. A top is 0.3 above its close and a bottom 0.3
// below, because bars widen each session by 0.3.
func path(turns ...float64) []chart.Bar {
	const leg = 6
	return bars((len(turns)-1)*leg+1, func(i int) float64 {
		k := min(i/leg, len(turns)-2)
		from, to := turns[k], turns[k+1]
		return from + (to-from)*float64(i-k*leg)/leg
	})
}

const tolerance = 0.5

// closingAt moves the close of the last session, which no swing point needs.
func closingAt(b []chart.Bar, price float64) []chart.Bar {
	last := &b[len(b)-1]
	last.Close, last.Low = price, min(last.Low, price)
	return b
}

func figureOf(t *testing.T, b []chart.Bar) *chart.Figure {
	t.Helper()
	return chart.FigureOf(b, chart.Pivots(b, 3), tolerance)
}

func TestFigures(t *testing.T) {
	for name, tt := range map[string]struct {
		bars      []chart.Bar
		kind      chart.FigureKind
		direction chart.Direction
		broken    bool
		target    float64
	}{
		// Tops at 20.3 and 20.5 over a neckline at 14.7: the move is 5.8 down.
		"double top":        {path(10, 20, 15, 20.2, 17), chart.DoubleTop, chart.Bearish, false, 14.7 - 5.8},
		"broken double top": {path(10, 20, 15, 20.2, 13), chart.DoubleTop, chart.Bearish, true, 14.7 - 5.8},
		"double bottom":     {path(20, 10, 15, 10.2, 13), chart.DoubleBottom, chart.Bullish, false, 15.3 + 5.6},
		// The close went above the neckline at 15.3 and fell back under it.
		"failed break":       {path(20, 10, 15, 10.2, 16, 14), chart.DoubleBottom, chart.Bullish, false, 15.3 + 5.6},
		"head and shoulders": {path(10, 18, 14, 22, 14, 18, 12), chart.HeadAndShoulders, chart.Bearish, true, 13.7 - (22.3 - 13.7)},
		"inverse head and shoulders": {path(22, 14, 18, 10, 18, 14, 20), chart.InverseHeadAndShoulders, chart.Bullish, true,
			18.3 + (18.3 - 9.7)},
		// Highs at 20.3 and 20.4, lows rising from 13.7 to 15.7. The height
		// where the figure starts is 6.6.
		"ascending triangle":        {path(10, 20, 14, 20.1, 16, 19), chart.AscendingTriangle, chart.Bullish, false, 0},
		"broken ascending triangle": {path(10, 20, 14, 20.1, 16, 23), chart.AscendingTriangle, chart.Bullish, true, 0},
		"descending triangle":       {path(30, 20, 26, 20.1, 24, 21), chart.DescendingTriangle, chart.Bearish, false, 0},
		"symmetrical triangle":      {path(10, 20, 12, 18, 14, 16), chart.SymmetricalTriangle, "", false, 0},
		"broken symmetrical up":     {path(10, 20, 12, 18, 14, 21), chart.SymmetricalTriangle, chart.Bullish, true, 0},
		"rectangle":                 {path(10, 20, 14, 20.1, 14.1, 17), chart.Rectangle, "", false, 0},
		"rectangle broken down":     {closingAt(path(10, 20, 14, 20.1, 14.1, 17), 12), chart.Rectangle, chart.Bearish, true, 0},
		"bull flag after a pole":    {path(14, 10, 20, 18, 19.5, 17.5, 18.5), chart.BullFlag, chart.Bullish, false, 0},
		"bear flag after a pole":    {path(16, 20, 10, 12, 10.5, 12.5, 11.5), chart.BearFlag, chart.Bearish, false, 0},
		"broken bull flag":          {path(14, 10, 20, 18, 19.5, 17.5, 21), chart.BullFlag, chart.Bullish, true, 0},
	} {
		t.Run(name, func(t *testing.T) {
			got := figureOf(t, tt.bars)
			if got == nil {
				t.Fatal("no figure")
			}
			if got.Kind != tt.kind || got.Direction != tt.direction || got.Broken != tt.broken {
				t.Fatalf("got %s %q broken %v", got.Kind, got.Direction, got.Broken)
			}
			last := tt.bars[len(tt.bars)-1].Date
			if !got.Line.To.Date.Equal(last) {
				t.Errorf("the line ends on %v, not on the last session", got.Line.To.Date)
			}
			if len(got.Points) < 3 {
				t.Errorf("points %+v", got.Points)
			}
			if tt.direction == "" && got.Target != nil {
				t.Errorf("a figure without a direction has no target, got %v", *got.Target)
			}
			if tt.target != 0 && (got.Target == nil || !close(*got.Target, tt.target)) {
				t.Errorf("target %v, want %v", got.Target, tt.target)
			}
		})
	}
}

func TestFigureTargets(t *testing.T) {
	asc := figureOf(t, path(10, 20, 14, 20.1, 16, 19))
	// The upper line runs from 20.3 to 20.4 over 12 sessions and on to the last
	// one; the height where the figure starts is 20.3 - 13.7.
	upper := 20.4 + 0.1/12*12
	if asc.Target == nil || !close(*asc.Target, upper+6.6) || !close(asc.Line.To.Price, upper) {
		t.Errorf("target %v, line to %v", asc.Target, asc.Line.To.Price)
	}
	if asc.Other == nil || !close(asc.Other.To.Price, 15.7+2.0/12*6) {
		t.Errorf("lower line %+v", asc.Other)
	}
	flag := figureOf(t, path(14, 10, 20, 18, 19.5, 17.5, 18.5))
	// The pole runs from 9.7 to 20.3.
	if flag.Target == nil || !close(*flag.Target, flag.Line.To.Price+10.6) {
		t.Errorf("flag target %v, line to %v", flag.Target, flag.Line.To.Price)
	}
}

func TestNoFigure(t *testing.T) {
	for name, b := range map[string][]chart.Bar{
		"a rising zigzag":       path(10, 14, 12, 16, 14, 18, 16),
		"tops too far apart":    path(10, 20, 15, 22, 17),
		"too few swing points":  path(10, 20, 15),
		"a pole with one swing": path(14, 10, 20, 18, 19),
		// A double top long ago, followed by a rise to new highs.
		"stale": path(10, 20, 15, 20.2, 17, 24, 21, 27, 24, 30, 27),
	} {
		if got := figureOf(t, b); got != nil {
			t.Errorf("%s: got %s", name, got.Kind)
		}
	}
}

func TestHorizonsCarryTheirFigure(t *testing.T) {
	got, ok := chart.AnalyseHorizon(path(5, 10, 20, 15, 20.2, 17), chart.Short)
	if !ok || got.Figure == nil || got.Figure.Kind != chart.DoubleTop {
		t.Fatalf("got %+v, %v", got.Figure, ok)
	}
}

func TestTriangleSidesMustNotHaveCrossed(t *testing.T) {
	// The highs fall by 12 in 12 sessions over flat lows, so the sides met
	// before the last session.
	if got := figureOf(t, path(10, 30, 12, 18, 12.4, 14)); got != nil && got.Kind == chart.DescendingTriangle {
		t.Errorf("got %+v", got)
	}
}

func TestTargetsStayAboveZero(t *testing.T) {
	// A double top whose move would take the price below zero.
	got := figureOf(t, path(1, 6, 1, 6.2, 3))
	if got == nil || got.Kind != chart.DoubleTop || got.Target != nil {
		t.Errorf("got %+v", got)
	}
}

// Random walks must never break the reading, and what it finds must hold.
func TestFiguresOfRandomWalks(t *testing.T) {
	for seed := range uint64(500) {
		r := rand.New(rand.NewPCG(seed, 1))
		price := 50.0
		walk := bars(120, func(int) float64 {
			price = max(1, price+r.NormFloat64())
			return price
		})
		for _, k := range []int{3, 5} {
			f := chart.FigureOf(walk, chart.Pivots(walk, k), 0.5)
			if f == nil {
				continue
			}
			if f.Target != nil && *f.Target <= 0 || len(f.Points) < 3 || f.Direction == "" && f.Target != nil {
				t.Fatalf("seed %d: %+v", seed, f)
			}
		}
	}
}
