package chart_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
)

// bars builds daily bars whose close follows f.
func bars(n int, f func(i int) float64) []chart.Bar {
	out := make([]chart.Bar, n)
	previous := f(0)
	for i := range out {
		c := f(i)
		out[i] = chart.Bar{Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i),
			Open: previous, High: max(previous, c) + 0.3, Low: min(previous, c) - 0.3, Close: c}
		previous = c
	}
	return out
}

func near(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 0.01 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestIndicatorsOfALine(t *testing.T) {
	// Rises by 1 a day: every indicator has a value that can be derived by hand.
	got := chart.Indicate(bars(250, func(i int) float64 { return 100 + float64(i) }))
	near(t, "SMA20", got.SMA20, 339.5)
	near(t, "SMA50", got.SMA50, 324.5)
	near(t, "SMA200", got.SMA200, 249.5)
	near(t, "RSI", got.RSI, 100)
	near(t, "ATR", got.ATR, 1.6)
	near(t, "ADX", got.ADX, 100)
	near(t, "upper band", got.BollingerUpper, 339.5+2*math.Sqrt(33.25))
	near(t, "lower band", got.BollingerLower, 339.5-2*math.Sqrt(33.25))
	// An exponential average of a straight line lags it by (n-1)/2 sessions.
	near(t, "EMA9", got.EMA9, 349-4)
	near(t, "EMA21", got.EMA21, 349-10)
	near(t, "MACD", got.MACD, 12.5-5.5)
	near(t, "MACD signal", got.MACDSignal, 7)
	// The close is 14.3 above the lowest low of 14 sessions, 334.7, and the
	// highest high is 0.3 above the close.
	near(t, "%K", got.StochasticK, 100*14.3/14.6)
	near(t, "%D", got.StochasticD, 100*14.3/14.6)
}

func TestVolumeIndicators(t *testing.T) {
	closes := []float64{10, 11, 10.5, 10.5, 12}
	series := bars(25, func(i int) float64 { return closes[max(0, i-20)] })
	for i := range series {
		series[i].Volume = 100
		if i >= 20 {
			series[i].Volume = float64(100 * (i - 19))
		}
	}
	got := chart.Indicate(series)
	// Up 200, down 300, unchanged and up 500.
	near(t, "OBV", got.OBV, 400)
	near(t, "volume", got.Volume, 500)
	near(t, "average volume", got.VolumeAverage, (15*100+100+200+300+400+500)/20.0)
}

// The closes and the result are the well-known example of StockCharts.
func TestRSIReference(t *testing.T) {
	closes := []float64{44.3389, 44.0902, 44.1497, 43.6124, 44.3278, 44.8264, 45.0955, 45.4245, 45.8433, 46.0826, 45.8931, 46.0328, 45.6140, 46.2820, 46.2820, 46.0028}
	near(t, "RSI", chart.Indicate(bars(15, func(i int) float64 { return closes[i] })).RSI, 70.53)
	near(t, "RSI", chart.Indicate(bars(16, func(i int) float64 { return closes[i] })).RSI, 66.32)
}

func TestShortHistoryLeavesIndicatorsOut(t *testing.T) {
	got := chart.Indicate(bars(19, func(int) float64 { return 10 }))
	if got.SMA20 != nil || got.SMA50 != nil || got.ADX != nil || got.MACD != nil || got.RSI == nil || got.EMA9 == nil {
		t.Errorf("got %+v", got)
	}
	if got := chart.Indicate(nil); got != (chart.Indicators{}) {
		t.Errorf("no bars: %+v", got)
	}
}

func TestRegimes(t *testing.T) {
	wave := func(i int) float64 { return math.Sin(float64(i) / 1.5) }
	for name, tt := range map[string]struct {
		bars []chart.Bar
		want chart.Regime
	}{
		"uptrend":   {bars(250, func(i int) float64 { return 50 + 0.4*float64(i) + wave(i) }), chart.Uptrend},
		"downtrend": {bars(250, func(i int) float64 { return 200 - 0.4*float64(i) + wave(i) }), chart.Downtrend},
		"range":     {bars(250, func(i int) float64 { return 100 + 2*math.Sin(float64(i)/1.9) }), chart.Range},
		"bullish reversal": {bars(250, func(i int) float64 {
			if i < 244 {
				return 200 - 0.5*float64(i)
			}
			return 78.5 + 2.5*float64(i-243)
		}), chart.BullishReversal},
		"bearish reversal": {bars(250, func(i int) float64 {
			if i < 244 {
				return 80 + 0.5*float64(i)
			}
			return 201.5 - 2.5*float64(i-243)
		}), chart.BearishReversal},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := chart.Analyse(tt.bars, chart.DefaultThresholds)
			if !ok || got.Regime != tt.want {
				t.Fatalf("got %+v, %v, want %s", got, ok, tt.want)
			}
			agreeing := 0
			for _, c := range got.Checks {
				if c.Supports {
					agreeing++
				}
			}
			if len(got.Checks) == 0 || got.Score != float64(agreeing)/float64(len(got.Checks)) || got.Score < 0.5 {
				t.Errorf("score %v does not follow from %+v", got.Score, got.Checks)
			}
			if got.Support >= got.Resistance {
				t.Errorf("support %v, resistance %v", got.Support, got.Resistance)
			}
		})
	}
	if _, ok := chart.Analyse(bars(59, wave), chart.DefaultThresholds); ok {
		t.Error("59 sessions are too few")
	}
}

func TestThresholdsChangeTheRegime(t *testing.T) {
	trend := bars(250, func(i int) float64 { return 50 + 0.4*float64(i) + math.Sin(float64(i)/1.5) })
	if got, _ := chart.Analyse(trend, chart.Thresholds{TrendADX: 101, Oversold: 30, Overbought: 70}); got.Regime != chart.Range {
		t.Errorf("regime = %s", got.Regime)
	}
}

func TestSinceCorporateAction(t *testing.T) {
	for name, tt := range map[string]struct {
		open         float64
		distribution int
		want         int
	}{
		"split":    {50, 101, 40},
		"grouping": {1000, 101, 40},
		"dividend": {95, 101, 100},
		"crash":    {50, 100, 100},
	} {
		series := bars(100, func(i int) float64 {
			if i < 60 {
				return 100
			}
			return tt.open
		})
		for i := range series {
			series[i].Distribution = 100
			if i >= 60 {
				series[i].Distribution = tt.distribution
			}
		}
		series[60].Open = tt.open
		if i, found := chart.FirstCorporateAction(series); found != (tt.want != 100) || found && i != 60 {
			t.Errorf("%s: first at %d, %v", name, i, found)
		}
		if got := chart.SinceCorporateAction(series); len(got) != tt.want {
			t.Errorf("%s: %d bars left, want %d", name, len(got), tt.want)
		}
	}
}

// Prices are not adjusted. A split or grouping of a usual ratio divides the
// bars before it, so the history reads on; any other such gap still ends it.
func TestAdjustedUndoesSplits(t *testing.T) {
	for name, tt := range map[string]struct {
		open       float64
		bars       int
		firstClose float64
	}{
		"split 2 for 1": {50, 100, 50},
		"grouping 1:10": {1000, 100, 1000},
		"odd gap":       {60, 40, 60},
		"dividend":      {95, 100, 100},
	} {
		series := bars(100, func(i int) float64 {
			if i < 60 {
				return 100
			}
			return tt.open
		})
		for i := range series {
			series[i].Distribution = 100
			if i >= 60 {
				series[i].Distribution = 101
			}
		}
		series[60].Open = tt.open
		got := chart.Adjusted(series)
		if len(got) != tt.bars || got[0].Close != tt.firstClose || got[len(got)-1] != series[len(series)-1] {
			t.Errorf("%s: %d bars, first close %v", name, len(got), got[0].Close)
		}
	}
	// The series given is not changed.
	series := bars(3, func(int) float64 { return 100 })
	series[2].Open, series[2].Distribution = 50, 1
	_ = chart.Adjusted(series)
	if series[0].Close != 100 {
		t.Error("the bars given were changed")
	}
}

func TestAdjustKeepsTheBarsBeforeAnOddGap(t *testing.T) {
	// A split of 2 for 1 at 80, after a gap of no usual ratio at 40.
	series := bars(100, func(i int) float64 {
		switch {
		case i < 40:
			return 100
		case i < 80:
			return 60
		}
		return 30
	})
	for i := range series {
		series[i].Distribution = i / 40
	}
	series[40].Open, series[80].Open = 60, 30
	got, from := chart.Adjust(series)
	if from != 40 || len(got) != 100 || got[0].Close != 50 || got[50].Close != 30 || got[99].Close != 30 {
		t.Errorf("from %d, closes %v %v %v", from, got[0].Close, got[50].Close, got[99].Close)
	}
}
