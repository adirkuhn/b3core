package chart

import (
	"math"
	"testing"
	"time"
)

func barsAt(values ...float64) []Bar {
	bars := make([]Bar, len(values))
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for i, v := range values {
		bars[i] = Bar{Date: day.AddDate(0, 0, i), Open: v, High: v + 0.5, Low: v - 0.5, Close: v, Volume: 100}
	}
	return bars
}

func rising(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = float64(i + 1)
	}
	return out
}

func TestTurnsAreWhereTheCloseCrossesEachAverage(t *testing.T) {
	bars := barsAt(rising(60)...)
	horizons := []HorizonAnalysis{
		{Horizon: Short, Trend: TrendDown, Bars: bars, Average: EMA21, AverageValue: 41},
		// The mean of 11 to 60 is 35.5; a close of 36 drops the 11 and makes the mean 36.
		{Horizon: Medium, Trend: TrendDown, Bars: bars, Average: SMA50, AverageValue: 35.5},
		{Horizon: Long, Trend: TrendUp, Bars: bars, Average: SMA40W, AverageValue: 40},
	}
	got := turns(Decision{Action: Enter, Direction: Bullish}, horizons)
	if len(got) != 2 || got[0].Horizon != Short || got[0].Price != 41 || got[1].Horizon != Medium || math.Abs(got[1].Price-36) > 1e-9 {
		t.Errorf("turns = %+v", got)
	}
	if got := turns(Decision{Action: Enter, Direction: Bearish}, horizons); len(got) != 1 || got[0].Horizon != Long {
		t.Errorf("bearish turns = %+v", got)
	}
}

func TestTheWatchOfABullishEntry(t *testing.T) {
	bars := barsAt(rising(60)...)
	bars[59].Volume = 300
	a := Analysis{
		Indicators: Indicators{ATR: new(1.0), RSI: new(56.0), Volume: new(300.0), VolumeAverage: new(150.0)},
		Support:    38.73, Resistance: 44,
		Ranges:   []Extremes{{Sessions: 20, Low: 38.73, High: 44}, {Sessions: 100, Low: 30, High: 52}},
		Decision: Decision{Action: Enter, Direction: Bullish, Reason: AboveAverage, Trigger: new(38.73)},
	}
	bars[59].Close, bars[59].High = 41.5, 41.9
	w := watchOf(bars, a, nil)
	if w == nil {
		t.Fatal("no watch")
	}
	if w.Confirm != 41.9 || w.Target != 44 || w.Projected || w.Stop == nil || *w.Stop != 38.73 {
		t.Errorf("watch = %+v", w)
	}
	// 2.5 to gain against 2.77 to lose; three usual days to the target.
	if w.RewardRisk == nil || math.Abs(*w.RewardRisk-2.5/2.77) > 1e-9 || w.Pace != 3 {
		t.Errorf("reward to risk %v, pace %d", w.RewardRisk, w.Pace)
	}
	if w.VolumeRatio == nil || *w.VolumeRatio != 2 || w.RSI != 56 {
		t.Errorf("volume %v, rsi %v", w.VolumeRatio, w.RSI)
	}
	// Beyond every level, the target is two usual days away.
	a.Resistance, a.Ranges = 41.6, nil
	if w := watchOf(bars, a, nil); w.Target != 43.5 || !w.Projected {
		t.Errorf("projected = %+v", w)
	}
	// Without a direction there is nothing to watch.
	a.Decision = Decision{Action: Wait, Reason: MidRange}
	if w := watchOf(bars, a, nil); w != nil {
		t.Errorf("watch of a middle = %+v", w)
	}
}

func TestTheWaitOfABearishTrendWatchesItsTrigger(t *testing.T) {
	bars := barsAt(rising(60)...)
	a := Analysis{Indicators: Indicators{ATR: new(1.0), RSI: new(40.0)}, Support: 50, Resistance: 61,
		Decision: Decision{Action: Wait, Direction: Bearish, Reason: AboveAverage, Trigger: new(58.0)}}
	w := watchOf(bars, a, nil)
	if w.Confirm != 58 || w.Target != 50 || w.Stop == nil || *w.Stop != 61 {
		t.Errorf("watch = %+v", w)
	}
}

func TestTheHistoryCountsEpisodesAndTheirOutcomes(t *testing.T) {
	// Days 0 to 2 are one episode that reaches its target on day 3; day 6
	// starts one that is stopped on day 8; day 10 starts one with no outcome.
	bars := barsAt(10, 10, 10, 10.6, 11.2, 10, 10, 9.6, 9.2, 10, 10, 10)
	same := map[int]bool{0: true, 1: true, 2: true, 6: true, 10: true}
	got := history(bars, 0, Bullish, func(i int) (bool, float64, float64) { return same[i], 11, 9 })
	if got.Episodes != 3 || got.Target != 1 || got.Stop != 1 || got.ToTarget == nil || *got.ToTarget != 3 ||
		got.ToStop == nil || *got.ToStop != 2 {
		t.Errorf("history = %+v", got)
	}
}

func BenchmarkWatchOf(b *testing.B) {
	values := make([]float64, 520)
	price := 40.0
	for i := range values {
		price *= 1 + 0.02*math.Sin(float64(i)/7) + 0.01*math.Cos(float64(i)/3)
		values[i] = price
	}
	bars := barsAt(values...)
	a, _ := Analyse(bars[len(bars)-300:], DefaultThresholds)
	a.Decision = Decision{Action: Enter, Direction: Bullish, Reason: AboveAverage, Trigger: new(a.Support)}
	for b.Loop() {
		WatchOf(bars, a, nil, DefaultThresholds)
	}
}
