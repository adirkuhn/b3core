package chart

import (
	"math"
	"slices"
	"time"
)

// Horizon is how far a reading looks.
type Horizon string

// The horizons.
const (
	Short  Horizon = "short"
	Medium Horizon = "medium"
	Long   Horizon = "long"
)

// Trend is the direction of a horizon.
type Trend string

// The trends.
const (
	TrendUp       Trend = "up"
	TrendDown     Trend = "down"
	TrendSideways Trend = "sideways"
)

// Average names the moving average of a horizon.
type Average string

// The averages of the horizons.
const (
	EMA21 Average = "ema21"
	SMA50 Average = "sma50"
	// SMA40W is the average of 40 weeks, about 200 sessions.
	SMA40W Average = "sma40w"
)

type horizonSpec struct {
	interval Interval
	// window is how many bars the horizon reads.
	window  int
	average Average
	length  int
	pivots  int
}

var horizonSpecs = map[Horizon]horizonSpec{
	Short:  {Daily, 60, EMA21, 21, 3},
	Medium: {Daily, 250, SMA50, 50, 5},
	Long:   {Weekly, 104, SMA40W, 40, 3},
}

// slopeBars is how far back the slope of an average is measured.
const slopeBars = 5

// HorizonAnalysis is what one horizon says.
type HorizonAnalysis struct {
	Horizon Horizon
	// Bars are the bars it read: daily, or weekly for the long horizon.
	Bars    []Bar
	Trend   Trend
	Average Average
	// AverageValue is the average on the last bar.
	AverageValue float64
	// Line is nil when the swings do not form a trend.
	Line   *Line
	Pivots []Pivot
	Zones  []Zone
	// Support and Resistance are the nearest zones below and above the price.
	Support    *Zone
	Resistance *Zone
	Patterns   []Pattern
	// Figure is nil when the last swing points form none.
	Figure *Figure
}

// Horizons reads the short, medium and long horizons of daily bars. A horizon
// without enough history is left out.
func Horizons(daily []Bar) []HorizonAnalysis {
	weekly := Resample(daily, Weekly)
	var out []HorizonAnalysis
	for _, h := range []Horizon{Short, Medium, Long} {
		bars := daily
		if horizonSpecs[h].interval == Weekly {
			bars = weekly
		}
		if a, ok := AnalyseHorizon(bars, h); ok {
			out = append(out, a)
		}
	}
	return out
}

// AnalyseHorizon reads one horizon from bars of its interval. It returns false
// when the bars do not cover the average and its slope.
func AnalyseHorizon(bars []Bar, h Horizon) (HorizonAnalysis, bool) {
	spec := horizonSpecs[h]
	if len(bars) < spec.length+slopeBars {
		return HorizonAnalysis{}, false
	}
	averageOf := func(b []Bar) float64 {
		if spec.average == EMA21 {
			return *EMA(b, spec.length)
		}
		return *sma(b, spec.length)
	}
	now, before := averageOf(bars), averageOf(bars[:len(bars)-slopeBars])
	window := bars[max(0, len(bars)-spec.window):]
	last := window[len(window)-1]
	a := HorizonAnalysis{Horizon: h, Bars: window, Average: spec.average, AverageValue: now}
	a.Pivots = Pivots(window, spec.pivots)
	a.Patterns = Patterns(window, a.Pivots)
	a.Trend = trendOf(last.Close, now, before, a.Pivots)
	if a.Trend != TrendSideways {
		if line, ok := trendLine(window, a.Pivots, a.Trend == TrendDown); ok {
			a.Line = &line
		}
	}
	atr, _, _, _ := directional(window)
	gap := 0.0
	if atr != nil {
		gap = *atr / 2
	}
	a.Zones = Zones(a.Pivots, gap)
	a.Figure = FigureOf(window, a.Pivots, gap)
	a.Support, a.Resistance = NearestZones(a.Zones, last.Close)
	return a, true
}

// trendOf counts three votes: the slope of the average, the price against it,
// and whether both the last highs and the last lows rose or fell. Two of them
// make a trend.
func trendOf(close, average, before float64, pivots []Pivot) Trend {
	vote := sign(average-before) + sign(close-average)
	highs, lows := lastTwo(pivots, SwingHigh), lastTwo(pivots, SwingLow)
	if len(highs) == 2 && len(lows) == 2 {
		h, l := sign(highs[1]-highs[0]), sign(lows[1]-lows[0])
		if h == l {
			vote += h
		}
	}
	switch {
	case vote >= 2:
		return TrendUp
	case vote <= -2:
		return TrendDown
	default:
		return TrendSideways
	}
}

func sign(x float64) int {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	default:
		return 0
	}
}

func lastTwo(pivots []Pivot, kind PivotKind) []float64 {
	var prices []float64
	for _, p := range pivots {
		if p.Kind == kind {
			prices = append(prices, p.Price)
		}
	}
	return prices[max(0, len(prices)-2):]
}

// EMA is the exponential average of the closes, started from the simple
// average of the first n. It is nil for a shorter history.
func EMA(bars []Bar, n int) *float64 {
	values := emaOf(closes(bars), n)
	if values == nil {
		return nil
	}
	return new(values[len(values)-1])
}

// Zone is a band of prices where the price turned.
type Zone struct {
	Low, High float64
	// Strength is how many times the price turned in the zone.
	Strength int
	Touches  []time.Time
}

// Zones joins swing points less than gap apart, from the lowest price up.
func Zones(pivots []Pivot, gap float64) []Zone {
	sorted := slices.Clone(pivots)
	slices.SortStableFunc(sorted, func(a, b Pivot) int {
		switch {
		case a.Price < b.Price:
			return -1
		case a.Price > b.Price:
			return 1
		default:
			return a.Date.Compare(b.Date)
		}
	})
	var zones []Zone
	for _, p := range sorted {
		if n := len(zones); n > 0 && p.Price-zones[n-1].High <= gap {
			z := &zones[n-1]
			z.High, z.Strength, z.Touches = p.Price, z.Strength+1, append(z.Touches, p.Date)
			continue
		}
		zones = append(zones, Zone{Low: p.Price, High: p.Price, Strength: 1, Touches: []time.Time{p.Date}})
	}
	for i := range zones {
		slices.SortFunc(zones[i].Touches, time.Time.Compare)
	}
	return zones
}

// Mid is the middle of a zone.
func (z Zone) Mid() float64 { return (z.Low + z.High) / 2 }

// NearestZones are the highest zone whose middle is at or under the price, and
// the lowest one above it.
func NearestZones(zones []Zone, price float64) (support, resistance *Zone) {
	for i := range zones {
		z := &zones[i]
		if z.Mid() <= price {
			support = z
		} else if resistance == nil {
			resistance = z
		}
	}
	return support, resistance
}

// AgreementKind says how the horizons relate.
type AgreementKind string

// The kinds of agreement.
const (
	// Aligned: every horizon has the same trend.
	Aligned AgreementKind = "aligned"
	// Pullback: the longer horizons agree and the short one goes against them or pauses.
	Pullback AgreementKind = "pullback"
	// Turning: the shorter horizons agree against the long one.
	Turning AgreementKind = "turning"
	Mixed   AgreementKind = "mixed"
)

// SharedLevel is a price where zones of several horizons meet.
type SharedLevel struct {
	Price    float64
	Horizons []Horizon
}

// Agreement relates the horizons. Direction is the trend that the agreement
// follows, sideways when mixed.
type Agreement struct {
	Kind      AgreementKind
	Direction Trend
	Shared    []SharedLevel
}

const (
	// sharedGap is how close, as a share of the price, zones must be to meet.
	sharedGap = 0.01
	// sharedRange is how far from the price shared levels are looked for.
	sharedRange = 0.15
)

// Agree relates the horizons, given from the short to the long one.
func Agree(horizons []HorizonAnalysis, price float64) Agreement {
	trend := map[Horizon]Trend{}
	for _, h := range horizons {
		trend[h.Horizon] = h.Trend
	}
	s, m, l := trend[Short], trend[Medium], trend[Long]
	a := Agreement{Kind: Mixed, Direction: TrendSideways, Shared: shared(horizons, price)}
	_, hasLong := trend[Long]
	switch {
	case !hasLong && s == m && m != TrendSideways:
		a.Kind, a.Direction = Aligned, m
	case !hasLong && m != TrendSideways && s != m:
		a.Kind, a.Direction = Pullback, m
	case !hasLong:
	case s == m && m == l && m != TrendSideways:
		a.Kind, a.Direction = Aligned, m
	case m == l && m != TrendSideways:
		a.Kind, a.Direction = Pullback, m
	case s == m && m != TrendSideways:
		a.Kind, a.Direction = Turning, m
	}
	return a
}

func shared(horizons []HorizonAnalysis, price float64) []SharedLevel {
	type level struct {
		price   float64
		horizon Horizon
	}
	var levels []level
	for _, h := range horizons {
		for _, z := range h.Zones {
			if math.Abs(z.Mid()/price-1) <= sharedRange {
				levels = append(levels, level{z.Mid(), h.Horizon})
			}
		}
	}
	slices.SortFunc(levels, func(a, b level) int { return sign(a.price - b.price) })
	var out []SharedLevel
	flush := func(group []level) {
		var names []Horizon
		sum := 0.0
		for _, l := range group {
			sum += l.price
			if !slices.Contains(names, l.horizon) {
				names = append(names, l.horizon)
			}
		}
		if len(names) > 1 {
			order := map[Horizon]int{Short: 0, Medium: 1, Long: 2}
			slices.SortFunc(names, func(a, b Horizon) int { return order[a] - order[b] })
			out = append(out, SharedLevel{Price: sum / float64(len(group)), Horizons: names})
		}
	}
	var group []level
	for _, l := range levels {
		if len(group) > 0 && l.price-group[len(group)-1].price > sharedGap*group[len(group)-1].price {
			flush(group)
			group = nil
		}
		group = append(group, l)
	}
	if len(group) > 0 {
		flush(group)
	}
	return out
}

// Against lists the horizons whose trend goes against the direction of a
// decision, from the short to the long one.
func Against(d Decision, horizons []HorizonAnalysis) []Horizon {
	opposite := map[Direction]Trend{Bullish: TrendDown, Bearish: TrendUp}[d.Direction]
	var out []Horizon
	for _, h := range horizons {
		if opposite != "" && h.Trend == opposite {
			out = append(out, h.Horizon)
		}
	}
	return out
}
