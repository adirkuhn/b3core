package chart_test

import (
	"testing"

	"github.com/adirkuhn/b3core/domain/chart"
)

func TestRangesCoverTheirSessions(t *testing.T) {
	// The low rises and the high falls with each session, so older ones are wider.
	history := make([]chart.Bar, 120)
	for i := range history {
		history[i] = chart.Bar{Low: float64(i), High: float64(500 - i)}
	}
	got := chart.Ranges(history)
	want := []chart.Extremes{{Sessions: 20, Low: 100, High: 400}, {Sessions: 50, Low: 70, High: 430}, {Sessions: 100, Low: 20, High: 480}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %+v, want %+v", got[i], want[i])
		}
	}
}

func TestDecisionInARange(t *testing.T) {
	// The 20-session range runs from 38 to 45 and a usual day moves 1.
	analysis := func(longer ...chart.Extremes) chart.Analysis {
		return chart.Analysis{Regime: chart.Range, Support: 38, Resistance: 45,
			Ranges:     append([]chart.Extremes{{Sessions: 20, Low: 38, High: 45}}, longer...),
			Indicators: chart.Indicators{SMA20: new(41.0), RSI: new(50.0), ATR: new(1.0)}}
	}
	narrow := analysis(chart.Extremes{Sessions: 50, Low: 38, High: 45})
	narrow.Resistance = 40
	for name, tt := range map[string]struct {
		a     chart.Analysis
		close float64
		want  chart.Decision
	}{
		"support confirmed by 50": {analysis(chart.Extremes{Sessions: 50, Low: 37.2, High: 50}, chart.Extremes{Sessions: 100, Low: 30, High: 50}), 38.8,
			chart.Decision{Action: chart.Enter, Direction: chart.Bullish, Reason: chart.NearSupport, Trigger: new(38.0), Held: 50}},
		"support that held for 200": {analysis(chart.Extremes{Sessions: 50, Low: 38, High: 50}, chart.Extremes{Sessions: 100, Low: 38, High: 50}, chart.Extremes{Sessions: 200, Low: 37.5, High: 50}), 38.8,
			chart.Decision{Action: chart.Enter, Direction: chart.Bullish, Reason: chart.NearSupport, Trigger: new(38.0), Held: 200}},
		"support that 50 sessions broke": {analysis(chart.Extremes{Sessions: 50, Low: 34, High: 50}), 38.8,
			chart.Decision{Action: chart.Wait, Direction: chart.Bullish, Reason: chart.WeakSupport, Trigger: new(34.0)}},
		"resistance confirmed by 50": {analysis(chart.Extremes{Sessions: 50, Low: 30, High: 45.5}), 44.5,
			chart.Decision{Action: chart.Enter, Direction: chart.Bearish, Reason: chart.NearResistance, Trigger: new(45.0), Held: 50}},
		"resistance that 50 sessions broke": {analysis(chart.Extremes{Sessions: 50, Low: 30, High: 49}), 44.5,
			chart.Decision{Action: chart.Wait, Direction: chart.Bearish, Reason: chart.WeakResistance, Trigger: new(49.0)}},
		"less room than twice the risk": {narrow, 38.5, chart.Decision{Action: chart.Wait, Reason: chart.LittleRoom}},
	} {
		got := chart.Decide(tt.a, tt.close, chart.DefaultThresholds)
		if got.Action != tt.want.Action || got.Direction != tt.want.Direction || got.Reason != tt.want.Reason || got.Held != tt.want.Held || !samePrice(got.Trigger, tt.want.Trigger) {
			t.Errorf("%s: got %+v trigger %v", name, got, deref(got.Trigger))
		}
	}
}
