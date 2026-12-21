package chart_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
)

// zigzag rises for 6 sessions, falls for 6 and so on, from 20.
func zigzag(n int, step func(leg int) float64) []chart.Bar {
	return bars(n, func(i int) float64 {
		price := 20.0
		for j := 1; j <= i; j++ {
			leg := (j - 1) / 6
			if leg%2 == 0 {
				price += step(leg)
			} else {
				price -= step(leg)
			}
		}
		return price
	})
}

func TestPivotsAreTheExtremesAroundThem(t *testing.T) {
	b := zigzag(40, func(int) float64 { return 1 })
	got := chart.Pivots(b, 3)
	want := []struct {
		index int
		kind  chart.PivotKind
	}{{6, chart.SwingHigh}, {12, chart.SwingLow}, {18, chart.SwingHigh}, {24, chart.SwingLow}, {30, chart.SwingHigh}, {36, chart.SwingLow}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		p := got[i]
		if p.Index != w.index || p.Kind != w.kind || !p.Date.Equal(b[w.index].Date) {
			t.Errorf("pivot %d = %+v, want %+v", i, p, w)
		}
		if w.kind == chart.SwingHigh && p.Price != b[w.index].High || w.kind == chart.SwingLow && p.Price != b[w.index].Low {
			t.Errorf("pivot %d has price %v", i, p.Price)
		}
	}
}

func TestPivotsNeedBarsOnBothSides(t *testing.T) {
	b := bars(10, func(i int) float64 { return float64(i) })
	if got := chart.Pivots(b, 3); len(got) != 0 {
		t.Errorf("a straight line has no pivots: %+v", got)
	}
}

func TestATieIsOnePivot(t *testing.T) {
	b := bars(9, func(i int) float64 { return 10 })
	b[4].High, b[5].High = 12, 12
	got := chart.Pivots(b, 2)
	highs := 0
	for _, p := range got {
		if p.Kind == chart.SwingHigh {
			highs++
		}
	}
	if highs != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestPatternsCountAtSwingPointsAndOnTheLastSession(t *testing.T) {
	b := zigzag(30, func(int) float64 { return 1 })
	// A hammer shape at the price of the bar, so that the swing points stay where
	// they are. After a rise the same shape is a hanging man.
	hammer := func(i int) {
		c := b[i].Close
		b[i] = chart.Bar{Date: b[i].Date, Open: c - 0.2, High: c + 0.05, Low: c - 0.7, Close: c}
	}
	hammer(12) // at the swing low
	hammer(20) // in the middle of a leg
	hammer(29) // last session
	var at []int
	for _, p := range chart.Patterns(b, chart.Pivots(b, 3)) {
		if p.Candle == chart.Hammer || p.Candle == chart.HangingMan {
			at = append(at, p.Index)
		}
	}
	if len(at) != 2 || at[0] != 12 || at[1] != 29 {
		t.Errorf("hammers at %v, want 12 and 29", at)
	}
}

func TestTrendLineJoinsTheLastTwoSwings(t *testing.T) {
	// Each rise is shorter than the fall before it: lower highs.
	falling := zigzag(40, func(leg int) float64 { return 1 + 0.2*float64(leg%2) })
	pivots := chart.Pivots(falling, 3)
	line, ok := chart.TrendLine(falling, pivots, chart.Downtrend)
	if !ok {
		t.Fatal("no line in a downtrend with lower highs")
	}
	if !line.From.Date.Equal(falling[18].Date) || !line.To.Date.Equal(falling[39].Date) {
		t.Errorf("line from %v to %v", line.From.Date, line.To.Date)
	}
	slope := (falling[30].High - falling[18].High) / 12
	if want := falling[18].High + slope*21; !close(line.To.Price, want) {
		t.Errorf("line ends at %v, want %v", line.To.Price, want)
	}
	if _, ok := chart.TrendLine(falling, pivots, chart.Uptrend); ok {
		t.Error("an uptrend needs higher lows")
	}
	if _, ok := chart.TrendLine(falling, pivots, chart.Range); ok {
		t.Error("a range has no trend line")
	}
}

func close(a, b float64) bool { return a-b < 0.001 && b-a < 0.001 }

func TestDecision(t *testing.T) {
	analysis := func(r chart.Regime, rsi float64) chart.Analysis {
		return chart.Analysis{Regime: r, Support: 38, Resistance: 45,
			Indicators: chart.Indicators{SMA20: new(41.0), RSI: new(rsi), ATR: new(1.0)}}
	}
	th := chart.DefaultThresholds
	for name, tt := range map[string]struct {
		a     chart.Analysis
		close float64
		want  chart.Decision
	}{
		"uptrend above average":    {analysis(chart.Uptrend, 55), 42, chart.Decision{Action: chart.Enter, Direction: chart.Bullish, Reason: chart.AboveAverage, Trigger: new(38.0)}},
		"uptrend below average":    {analysis(chart.Uptrend, 55), 40, chart.Decision{Action: chart.Wait, Direction: chart.Bullish, Reason: chart.BelowAverage, Trigger: new(41.0)}},
		"uptrend overbought":       {analysis(chart.Uptrend, 75), 42, chart.Decision{Action: chart.Wait, Direction: chart.Bullish, Reason: chart.Overbought, Trigger: new(41.0)}},
		"downtrend below average":  {analysis(chart.Downtrend, 45), 40, chart.Decision{Action: chart.Enter, Direction: chart.Bearish, Reason: chart.BelowAverage, Trigger: new(42.0)}},
		"downtrend above average":  {analysis(chart.Downtrend, 45), 42, chart.Decision{Action: chart.Wait, Direction: chart.Bearish, Reason: chart.AboveAverage, Trigger: new(41.0)}},
		"downtrend oversold":       {analysis(chart.Downtrend, 25), 40, chart.Decision{Action: chart.Wait, Direction: chart.Bearish, Reason: chart.Oversold, Trigger: new(41.0)}},
		"range near support":       {analysis(chart.Range, 50), 38.8, chart.Decision{Action: chart.Enter, Direction: chart.Bullish, Reason: chart.NearSupport, Trigger: new(38.0)}},
		"range near resistance":    {analysis(chart.Range, 50), 44.5, chart.Decision{Action: chart.Enter, Direction: chart.Bearish, Reason: chart.NearResistance, Trigger: new(45.0)}},
		"range in the middle":      {analysis(chart.Range, 50), 41.5, chart.Decision{Action: chart.Wait, Reason: chart.MidRange}},
		"may turn up":              {analysis(chart.BullishReversal, 35), 40, chart.Decision{Action: chart.Wait, Direction: chart.Bullish, Reason: chart.Unconfirmed, Trigger: new(41.0)}},
		"may turn up, confirmed":   {analysis(chart.BullishReversal, 50), 42, chart.Decision{Action: chart.Enter, Direction: chart.Bullish, Reason: chart.AboveAverage, Trigger: new(38.0)}},
		"may turn down":            {analysis(chart.BearishReversal, 65), 42, chart.Decision{Action: chart.Wait, Direction: chart.Bearish, Reason: chart.Unconfirmed, Trigger: new(41.0)}},
		"may turn down, confirmed": {analysis(chart.BearishReversal, 50), 40, chart.Decision{Action: chart.Enter, Direction: chart.Bearish, Reason: chart.BelowAverage, Trigger: new(42.0)}},
	} {
		got := chart.Decide(tt.a, tt.close, th)
		if got.Action != tt.want.Action || got.Direction != tt.want.Direction || got.Reason != tt.want.Reason || !samePrice(got.Trigger, tt.want.Trigger) {
			t.Errorf("%s: got %+v trigger %v", name, got, deref(got.Trigger))
		}
	}
}

func samePrice(a, b *float64) bool {
	return a == nil && b == nil || a != nil && b != nil && close(*a, *b)
}

func deref(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestAnalyseDecides(t *testing.T) {
	falling := bars(80, func(i int) float64 { return 100 - 0.5*float64(i) })
	a, ok := chart.Analyse(falling, chart.DefaultThresholds)
	if !ok || a.Decision.Action == "" {
		t.Errorf("no decision: %+v", a.Decision)
	}
}

func TestResample(t *testing.T) {
	day := func(d string, o, h, l, c, v float64) chart.Bar {
		date, _ := time.Parse(time.DateOnly, d)
		return chart.Bar{Date: date, Open: o, High: h, Low: l, Close: c, Volume: v}
	}
	daily := []chart.Bar{
		day("2026-11-27", 10, 11, 9, 10.5, 100),  // Friday
		day("2026-11-30", 10.5, 12, 10, 11, 200), // Monday
		day("2026-12-02", 11, 11.5, 8, 9, 300),
		day("2026-12-04", 9, 10, 8.5, 9.5, 400),
	}
	weeks := chart.Resample(daily, chart.Weekly)
	want := []chart.Bar{day("2026-11-27", 10, 11, 9, 10.5, 100), day("2026-11-30", 10.5, 12, 8, 9.5, 900)}
	if len(weeks) != 2 || weeks[0] != want[0] || weeks[1] != want[1] {
		t.Errorf("weeks = %+v", weeks)
	}
	months := chart.Resample(daily, chart.Monthly)
	want = []chart.Bar{day("2026-11-27", 10, 12, 9, 11, 300), day("2026-12-02", 11, 11.5, 8, 9.5, 700)}
	if len(months) != 2 || months[0] != want[0] || months[1] != want[1] {
		t.Errorf("months = %+v", months)
	}
}
