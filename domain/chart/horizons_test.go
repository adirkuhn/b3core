package chart_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
)

func TestEMAStartsFromTheAverage(t *testing.T) {
	b := bars(5, func(i int) float64 { return float64(i + 1) })
	// The average of 1, 2 and 3 is 2; then 2 + (4-2)/2 = 3 and 3 + (5-3)/2 = 4.
	near(t, "EMA 3", chart.EMA(b, 3), 4)
	if chart.EMA(b, 6) != nil {
		t.Error("an EMA longer than the history")
	}
}

func TestZonesJoinNearbySwings(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 3, d, 0, 0, 0, 0, time.UTC) }
	pivots := []chart.Pivot{
		{Date: day(2), Price: 10.1, Kind: chart.SwingLow},
		{Date: day(9), Price: 12, Kind: chart.SwingHigh},
		{Date: day(16), Price: 10, Kind: chart.SwingLow},
		{Date: day(23), Price: 10.3, Kind: chart.SwingHigh},
	}
	got := chart.Zones(pivots, 0.25)
	if len(got) != 2 {
		t.Fatalf("zones = %+v", got)
	}
	low := got[0]
	if low.Low != 10 || low.High != 10.3 || low.Strength != 3 || len(low.Touches) != 3 || !low.Touches[0].Equal(day(2)) {
		t.Errorf("low zone = %+v", low)
	}
	if got[1].Low != 12 || got[1].High != 12 || got[1].Strength != 1 {
		t.Errorf("high zone = %+v", got[1])
	}
	support, resistance := chart.NearestZones(got, 11)
	if support == nil || support.Low != 10 || resistance == nil || resistance.Low != 12 {
		t.Errorf("support %+v, resistance %+v", support, resistance)
	}
	if support, _ := chart.NearestZones(got, 9); support != nil {
		t.Error("no support under the lowest zone")
	}
}

// rising draws higher highs and higher lows, around a line with the given slope.
func swinging(n int, slope float64) []chart.Bar {
	return bars(n, func(i int) float64 {
		wave := float64(i%10) - 5
		if wave < 0 {
			wave = -wave
		}
		return 50 + slope*float64(i) + wave
	})
}

func TestHorizonTrend(t *testing.T) {
	for name, tt := range map[string]struct {
		bars []chart.Bar
		want chart.Trend
	}{
		"rising":   {swinging(120, 0.3), chart.TrendUp},
		"falling":  {swinging(120, -0.3), chart.TrendDown},
		"sideways": {swinging(120, 0), chart.TrendSideways},
	} {
		h, ok := chart.AnalyseHorizon(tt.bars, chart.Medium)
		if !ok {
			t.Fatalf("%s: no analysis", name)
		}
		if h.Trend != tt.want {
			t.Errorf("%s: trend %q, want %q", name, h.Trend, tt.want)
		}
		if h.Horizon != chart.Medium || h.AverageValue <= 0 || len(h.Zones) == 0 {
			t.Errorf("%s: %+v", name, h)
		}
	}
	up, _ := chart.AnalyseHorizon(swinging(120, 0.3), chart.Medium)
	if up.Line == nil || up.Line.To.Price <= up.Line.From.Price {
		t.Errorf("a rising trend line: %+v", up.Line)
	}
	if _, ok := chart.AnalyseHorizon(swinging(40, 0.3), chart.Medium); ok {
		t.Error("the medium horizon needs more than 40 sessions")
	}
}

func TestHorizonsUseWeeksForTheLongOne(t *testing.T) {
	daily := swinging(600, 0.05)
	got := chart.Horizons(daily)
	if len(got) != 3 || got[0].Horizon != chart.Short || got[1].Horizon != chart.Medium || got[2].Horizon != chart.Long {
		t.Fatalf("horizons = %+v", got)
	}
	if weeks := got[2].Bars; !weeks[2].Date.Equal(weeks[1].Date.AddDate(0, 0, 7)) || weeks[1].Date.Weekday() != time.Monday {
		t.Errorf("the long horizon is not weekly: %v, %v", weeks[1].Date, weeks[2].Date)
	}
	if short := chart.Horizons(daily[:100]); len(short) != 2 {
		t.Errorf("100 sessions give the short and medium horizons only, got %d", len(short))
	}
}

func TestAgreement(t *testing.T) {
	h := func(name chart.Horizon, trend chart.Trend, zones ...float64) chart.HorizonAnalysis {
		a := chart.HorizonAnalysis{Horizon: name, Trend: trend}
		for _, z := range zones {
			a.Zones = append(a.Zones, chart.Zone{Low: z, High: z, Strength: 1})
		}
		return a
	}
	for name, tt := range map[string]struct {
		horizons  []chart.HorizonAnalysis
		kind      chart.AgreementKind
		direction chart.Trend
	}{
		"aligned":  {[]chart.HorizonAnalysis{h(chart.Short, chart.TrendUp), h(chart.Medium, chart.TrendUp), h(chart.Long, chart.TrendUp)}, chart.Aligned, chart.TrendUp},
		"pullback": {[]chart.HorizonAnalysis{h(chart.Short, chart.TrendUp), h(chart.Medium, chart.TrendDown), h(chart.Long, chart.TrendDown)}, chart.Pullback, chart.TrendDown},
		"pause":    {[]chart.HorizonAnalysis{h(chart.Short, chart.TrendSideways), h(chart.Medium, chart.TrendUp), h(chart.Long, chart.TrendUp)}, chart.Pullback, chart.TrendUp},
		"turning":  {[]chart.HorizonAnalysis{h(chart.Short, chart.TrendDown), h(chart.Medium, chart.TrendDown), h(chart.Long, chart.TrendUp)}, chart.Turning, chart.TrendDown},
		"mixed":    {[]chart.HorizonAnalysis{h(chart.Short, chart.TrendUp), h(chart.Medium, chart.TrendSideways), h(chart.Long, chart.TrendDown)}, chart.Mixed, chart.TrendSideways},
		"two only": {[]chart.HorizonAnalysis{h(chart.Short, chart.TrendDown), h(chart.Medium, chart.TrendDown)}, chart.Aligned, chart.TrendDown},
	} {
		got := chart.Agree(tt.horizons, 40)
		if got.Kind != tt.kind || got.Direction != tt.direction {
			t.Errorf("%s: got %+v", name, got)
		}
	}
	shared := chart.Agree([]chart.HorizonAnalysis{h(chart.Short, chart.TrendUp, 38.7, 44.9), h(chart.Medium, chart.TrendUp, 38.5), h(chart.Long, chart.TrendUp, 38.9, 60)}, 40).Shared
	if len(shared) != 1 || len(shared[0].Horizons) != 3 || shared[0].Price < 38.5 || shared[0].Price > 38.9 {
		t.Errorf("shared = %+v", shared)
	}
}

func TestHorizonsAgainstADecision(t *testing.T) {
	horizons := []chart.HorizonAnalysis{{Horizon: chart.Short, Trend: chart.TrendDown}, {Horizon: chart.Medium, Trend: chart.TrendSideways},
		{Horizon: chart.Long, Trend: chart.TrendUp}}
	if got := chart.Against(chart.Decision{Direction: chart.Bullish}, horizons); len(got) != 1 || got[0] != chart.Short {
		t.Errorf("bullish: got %v", got)
	}
	if got := chart.Against(chart.Decision{Direction: chart.Bearish}, horizons); len(got) != 1 || got[0] != chart.Long {
		t.Errorf("bearish: got %v", got)
	}
	if got := chart.Against(chart.Decision{Action: chart.Wait, Reason: chart.MidRange}, horizons); got != nil {
		t.Errorf("no direction: got %v", got)
	}
}
