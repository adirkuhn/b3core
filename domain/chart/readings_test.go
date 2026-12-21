package chart_test

import (
	"testing"

	"github.com/adirkuhn/b3core/domain/chart"
)

func TestReadingsOfARise(t *testing.T) {
	series := bars(250, func(i int) float64 { return 100 + float64(i) })
	got := chart.Read(series, chart.Indicate(series), chart.DefaultThresholds)
	want := chart.Readings{
		EMA9: chart.Above, EMA21: chart.Above, SMA20: chart.Above, SMA50: chart.Above, SMA200: chart.Above,
		RSI: chart.RSIOverbought, Stochastic: chart.StochasticOverbought, ADX: chart.ADXStrongUp,
		Bollinger: chart.UpperHalf, ATR: chart.LowRange, MACD: got.MACD,
	}
	if got != want {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestReadingsOfAFall(t *testing.T) {
	series := bars(250, func(i int) float64 { return 400 - float64(i) })
	got := chart.Read(series, chart.Indicate(series), chart.DefaultThresholds)
	if got.SMA50 != chart.Below || got.RSI != chart.RSIOversold || got.Stochastic != chart.StochasticOversold || got.ADX != chart.ADXStrongDown {
		t.Errorf("got %+v", got)
	}
}

func TestRSIReadings(t *testing.T) {
	for value, want := range map[float64]chart.RSIReading{75: chart.RSIOverbought, 70: chart.RSIOverbought, 55: chart.RSIBullish, 41: chart.RSIBearish, 30: chart.RSIOversold} {
		if got := chart.ReadRSI(value, chart.DefaultThresholds); got != want {
			t.Errorf("RSI %v: got %s, want %s", value, got, want)
		}
	}
}

func TestMACDCrossings(t *testing.T) {
	for name, tt := range map[string]struct {
		last float64
		want chart.MACDReading
	}{
		"up":   {101, chart.MACDCrossedUp},
		"down": {99, chart.MACDCrossedDown},
	} {
		// Flat for long enough that the MACD and its signal are both zero.
		series := bars(60, func(i int) float64 {
			if i == 59 {
				return tt.last
			}
			return 100
		})
		if got := chart.Read(series, chart.Indicate(series), chart.DefaultThresholds).MACD; got != tt.want {
			t.Errorf("%s: got %s, want %s", name, got, tt.want)
		}
	}
	rising := bars(80, func(i int) float64 { return 100 + float64(i*i)/100 })
	if got := chart.Read(rising, chart.Indicate(rising), chart.DefaultThresholds).MACD; got != chart.MACDAboveSignal {
		t.Errorf("an accelerating rise: got %s", got)
	}
}

func TestVolumeReadings(t *testing.T) {
	closes := []float64{10, 11, 10.5, 10.5, 12}
	series := bars(25, func(i int) float64 { return closes[max(0, i-20)] })
	for i := range series {
		series[i].Volume = 100
		if i >= 20 {
			series[i].Volume = float64(100 * (i - 19))
		}
	}
	got := chart.Read(series, chart.Indicate(series), chart.DefaultThresholds)
	if got.Volume != chart.HighVolume || got.OBV != chart.OBVConfirmsRise {
		t.Errorf("got volume %q and OBV %q", got.Volume, got.OBV)
	}
	for i := range series {
		series[i].Volume = 0
	}
	if got := chart.Read(series, chart.Indicate(series), chart.DefaultThresholds); got.Volume != "" || got.OBV != "" {
		t.Errorf("no volume: got %q and %q", got.Volume, got.OBV)
	}
}

func TestReadingsOfAShortHistory(t *testing.T) {
	series := bars(8, func(int) float64 { return 10 })
	if got := chart.Read(series, chart.Indicate(series), chart.DefaultThresholds); got != (chart.Readings{}) {
		t.Errorf("got %+v", got)
	}
}
