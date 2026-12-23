package chart

import "math"

// Regime is what the chart of an asset does at the moment.
type Regime string

// The regimes.
const (
	Uptrend         Regime = "uptrend"
	Downtrend       Regime = "downtrend"
	Range           Regime = "range"
	BullishReversal Regime = "bullish_reversal"
	BearishReversal Regime = "bearish_reversal"
)

// Thresholds decide between the regimes.
type Thresholds struct {
	// TrendADX is the lowest ADX of a trend.
	TrendADX float64
	// Oversold and Overbought are levels of the RSI.
	Oversold   float64
	Overbought float64
}

// DefaultThresholds are the values that Wilder proposed.
var DefaultThresholds = Thresholds{TrendADX: 25, Oversold: 30, Overbought: 70}

// Check is one observation that supports the regime or not.
type Check struct {
	Name     string
	Supports bool
}

// Analysis describes the last session of a chart.
type Analysis struct {
	Regime Regime
	// Score is the share of the checks that support the regime.
	Score      float64
	Checks     []Check
	Indicators Indicators
	// Readings say what the indicators mean for the last session.
	Readings Readings
	Candle   Candle
	// Support and Resistance are the extremes of the last 20 sessions.
	Support    float64
	Resistance float64
	// Ranges are the extremes of 20 sessions and longer.
	Ranges []Extremes
	// Pivots, Patterns and Trend are what a chart draws.
	Pivots   []Pivot
	Patterns []Pattern
	// Trend is nil when the swings do not form one.
	Trend    *Line
	Decision Decision
	// Setups are the latest setups, oldest first.
	Setups []Setup
}

const (
	minBars = 60
	// levelBars is how far support and resistance look back.
	levelBars = 20
	// turnBars is how long ago a reversal may have started.
	turnBars = 7
	// exGap separates a split or grouping from an ordinary dividend.
	exGap = 0.15
)

// CorporateActionGap is the move between a close and the next open, with a
// new distribution, from which the session counts as a split or grouping.
const CorporateActionGap = exGap

// Analyse classifies the chart. It returns false when the history is too short.
func Analyse(bars []Bar, t Thresholds) (Analysis, bool) {
	if len(bars) < minBars {
		return Analysis{}, false
	}
	last := bars[len(bars)-1]
	a := Analysis{Indicators: Indicate(bars), Candle: CandleAt(bars, len(bars)-1)}
	a.Readings = Read(bars, a.Indicators, t)
	a.Support, a.Resistance = extremes(bars[len(bars)-levelBars:])
	a.Ranges = Ranges(bars)
	for _, candidate := range []struct {
		regime Regime
		checks []Check
		// needed is how many checks must agree, and the first always must.
		needed int
	}{
		{BullishReversal, bullishReversal(bars, a, t), 3},
		{BearishReversal, bearishReversal(bars, a, t), 3},
		{Uptrend, trend(bars, a.Indicators, t, 1), 3},
		{Downtrend, trend(bars, a.Indicators, t, -1), 3},
		{Range, sideways(last, a.Indicators, t), 0},
	} {
		agreeing := count(candidate.checks)
		if candidate.needed > 0 && (!candidate.checks[0].Supports || agreeing < candidate.needed) {
			continue
		}
		a.Regime, a.Checks = candidate.regime, candidate.checks
		a.Score = float64(agreeing) / float64(len(candidate.checks))
		break
	}
	a.Pivots = Pivots(bars, PivotBars)
	a.Patterns = Patterns(bars, a.Pivots)
	if line, ok := TrendLine(bars, a.Pivots, a.Regime); ok {
		a.Trend = &line
	}
	a.Decision = Decide(a, last.Close, t)
	a.Setups = Setups(bars)
	return a, true
}

func count(checks []Check) int {
	n := 0
	for _, c := range checks {
		if c.Supports {
			n++
		}
	}
	return n
}

func extremes(bars []Bar) (low, high float64) {
	low, high = math.Inf(1), math.Inf(-1)
	for _, b := range bars {
		low, high = min(low, b.Low), max(high, b.High)
	}
	return low, high
}

// trend checks an uptrend with direction 1 and a downtrend with -1.
func trend(bars []Bar, i Indicators, t Thresholds, direction float64) []Check {
	last := bars[len(bars)-1].Close
	before := sma(bars[:len(bars)-5], 20)
	checks := []Check{
		{"strong_trend", i.ADX != nil && *i.ADX >= t.TrendADX && i.PlusDI != nil && (*i.PlusDI-*i.MinusDI)*direction > 0},
		{"beyond_sma20", (last-*i.SMA20)*direction > 0},
		{"sma20_beyond_sma50", (*i.SMA20-*i.SMA50)*direction > 0},
		{"sma20_slope", (*i.SMA20-*before)*direction > 0},
	}
	if i.SMA200 != nil {
		checks = append(checks, Check{"beyond_sma200", (last-*i.SMA200)*direction > 0})
	}
	return checks
}

func sideways(last Bar, i Indicators, t Thresholds) []Check {
	return []Check{
		{"weak_trend", i.ADX == nil || *i.ADX < t.TrendADX},
		{"inside_bands", last.Close <= *i.BollingerUpper && last.Close >= *i.BollingerLower},
		{"neutral_rsi", *i.RSI > t.Oversold && *i.RSI < t.Overbought},
		{"averages_close", math.Abs(*i.SMA20-*i.SMA50) <= 2**i.ATR},
	}
}

func bullishReversal(bars []Bar, a Analysis, t Thresholds) []Check {
	before := bars[:len(bars)-turnBars]
	_, recentHigh := extremes(bars[len(bars)-1-turnBars : len(bars)-1])
	return []Check{
		{"after_downtrend", *sma(before, 20) < *sma(before, 50)},
		{"rsi_left_oversold", *a.Indicators.RSI > t.Oversold && rsiReached(bars, func(v float64) bool { return v <= t.Oversold })},
		{"broke_recent_high", bars[len(bars)-1].Close > recentHigh},
		{"beyond_sma20", bars[len(bars)-1].Close > *a.Indicators.SMA20},
		{"bullish_candle_at_support", a.Candle.isBullish() && bars[len(bars)-1].Low-a.Support <= *a.Indicators.ATR},
	}
}

func bearishReversal(bars []Bar, a Analysis, t Thresholds) []Check {
	before := bars[:len(bars)-turnBars]
	recentLow, _ := extremes(bars[len(bars)-1-turnBars : len(bars)-1])
	return []Check{
		{"after_uptrend", *sma(before, 20) > *sma(before, 50)},
		{"rsi_left_overbought", *a.Indicators.RSI < t.Overbought && rsiReached(bars, func(v float64) bool { return v >= t.Overbought })},
		{"broke_recent_low", bars[len(bars)-1].Close < recentLow},
		{"beyond_sma20", bars[len(bars)-1].Close < *a.Indicators.SMA20},
		{"bearish_candle_at_resistance", a.Candle.isBearish() && a.Resistance-bars[len(bars)-1].High <= *a.Indicators.ATR},
	}
}

// rsiReached reports whether the RSI met the condition shortly before the last
// session.
func rsiReached(bars []Bar, met func(float64) bool) bool {
	for back := 1; back <= turnBars; back++ {
		if met(*rsi(bars[:len(bars)-back])) {
			return true
		}
	}
	return false
}

// FirstCorporateAction returns the index of the first bar after a split or
// similar event, and false without one.
func FirstCorporateAction(bars []Bar) (int, bool) {
	for i := 1; i < len(bars); i++ {
		if isCorporateAction(bars[i-1], bars[i]) {
			return i, true
		}
	}
	return 0, false
}

func isCorporateAction(before, after Bar) bool {
	return after.Distribution != before.Distribution && math.Abs(after.Open/before.Close-1) > exGap
}

// SinceCorporateAction drops the bars before the last split or similar event.
// Prices are not adjusted, so such an event would look like a crash. A real
// crash does not change the distribution number.
func SinceCorporateAction(bars []Bar) []Bar {
	for i := len(bars) - 1; i > 0; i-- {
		if isCorporateAction(bars[i-1], bars[i]) {
			return bars[i:]
		}
	}
	return bars
}
