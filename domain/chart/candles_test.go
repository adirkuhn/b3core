package chart_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
)

func ohlc(o, h, l, c float64) chart.Bar { return chart.Bar{Open: o, High: h, Low: l, Close: c} }

// leadIn builds six short sessions that move the price by step a day and end at the close end, so that the next session opens near end.
func leadIn(end, step float64) []chart.Bar {
	out := make([]chart.Bar, 6)
	for i := range out {
		c := end - step*float64(5-i)
		o := c - step/2
		if step == 0 {
			o = c - 0.5
		}
		out[i] = ohlc(o, max(o, c)+0.1, min(o, c)-0.1, c)
	}
	return out
}

// withDates numbers the sessions, as the patterns need no real calendar.
func withDates(bars []chart.Bar) []chart.Bar {
	for i := range bars {
		bars[i].Date = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i)
	}
	return bars
}

func TestCandles(t *testing.T) {
	const fall, rise = -0.5, 0.5
	for name, tt := range map[string]struct {
		step    float64 // the move of the sessions before the pattern
		pattern []chart.Bar
		want    chart.Candle
	}{
		// One session.
		"hammer after a fall":            {fall, []chart.Bar{ohlc(9.9, 10.15, 9, 10.1)}, chart.Hammer},
		"hanging man after a rise":       {rise, []chart.Bar{ohlc(10.1, 10.12, 9.2, 10)}, chart.HangingMan},
		"inverted hammer after a fall":   {fall, []chart.Bar{ohlc(9.9, 11, 9.85, 10.1)}, chart.InvertedHammer},
		"shooting star after a rise":     {rise, []chart.Bar{ohlc(10.1, 11.2, 9.85, 9.9)}, chart.ShootingStar},
		"doji":                           {0, []chart.Bar{ohlc(10, 10.5, 9.5, 10.02)}, chart.Doji},
		"bullish marubozu":               {0, []chart.Bar{ohlc(10, 11.01, 9.99, 11)}, chart.BullishMarubozu},
		"bearish marubozu":               {0, []chart.Bar{ohlc(11, 11.01, 9.99, 10)}, chart.BearishMarubozu},
		"hammer shape without a fall":    {0, []chart.Bar{ohlc(9.9, 10.15, 9, 10.1)}, chart.NoCandle},
		"ordinary session":               {0, []chart.Bar{ohlc(10, 10.6, 9.8, 10.4)}, chart.NoCandle},
		"session without trades":         {0, []chart.Bar{ohlc(10, 10, 10, 10)}, chart.NoCandle},
		"bullish engulfing after a fall": {fall, []chart.Bar{ohlc(10.3, 10.4, 9.9, 10), ohlc(9.9, 10.9, 9.8, 10.8)}, chart.BullishEngulfing},
		"bearish engulfing after a rise": {rise, []chart.Bar{ohlc(9.7, 10.1, 9.6, 10), ohlc(10.1, 10.2, 9.1, 9.2)}, chart.BearishEngulfing},
		"engulfing without a trend":      {0, []chart.Bar{ohlc(10.3, 10.4, 9.9, 10), ohlc(9.9, 10.9, 9.8, 10.8)}, chart.NoCandle},
		"bullish harami after a fall":    {fall, []chart.Bar{ohlc(11, 11.1, 9.9, 10), ohlc(10.2, 10.5, 10.1, 10.4)}, chart.BullishHarami},
		"bearish harami after a rise":    {rise, []chart.Bar{ohlc(9, 10.1, 8.9, 10), ohlc(9.8, 9.9, 9.5, 9.6)}, chart.BearishHarami},
		"piercing line after a fall":     {fall, []chart.Bar{ohlc(11, 11.1, 9.9, 10), ohlc(9.8, 10.8, 9.7, 10.7)}, chart.PiercingLine},
		"dark cloud cover after a rise":  {rise, []chart.Bar{ohlc(9, 10.1, 8.9, 10), ohlc(10.2, 10.3, 9.2, 9.3)}, chart.DarkCloudCover},
		// Three sessions.
		"morning star after a fall": {fall, []chart.Bar{ohlc(11, 11.1, 9.9, 10), ohlc(9.9, 10, 9.6, 9.8), ohlc(9.9, 10.8, 9.85, 10.7)}, chart.MorningStar},
		"evening star after a rise": {rise, []chart.Bar{ohlc(9, 10.1, 8.9, 10), ohlc(10.1, 10.4, 10, 10.2), ohlc(10.1, 10.15, 9.2, 9.3)}, chart.EveningStar},
		"three white soldiers":      {0, []chart.Bar{ohlc(10, 11.1, 9.9, 11), ohlc(10.5, 11.6, 10.4, 11.5), ohlc(11, 12.1, 10.9, 12)}, chart.ThreeWhiteSoldiers},
		"three black crows":         {0, []chart.Bar{ohlc(12, 12.1, 10.9, 11), ohlc(11.5, 11.6, 10.4, 10.5), ohlc(11, 11.1, 9.9, 10)}, chart.ThreeBlackCrows},
	} {
		t.Run(name, func(t *testing.T) {
			series := withDates(append(leadIn(tt.pattern[0].Open, tt.step), tt.pattern...))
			if got := chart.CandleAt(series, len(series)-1); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCandleAtTheFirstSession(t *testing.T) {
	if got := chart.CandleAt([]chart.Bar{ohlc(10, 11.01, 9.99, 11)}, 0); got != chart.NoCandle {
		t.Errorf("got %q: one session has nothing to compare with", got)
	}
}

func TestCandleBias(t *testing.T) {
	for _, c := range []chart.Candle{chart.Hammer, chart.InvertedHammer, chart.BullishEngulfing, chart.BullishHarami,
		chart.PiercingLine, chart.MorningStar, chart.ThreeWhiteSoldiers, chart.BullishMarubozu} {
		if c.Bias() != chart.Bullish {
			t.Errorf("%s is bullish", c)
		}
	}
	for _, c := range []chart.Candle{chart.HangingMan, chart.ShootingStar, chart.BearishEngulfing, chart.BearishHarami,
		chart.DarkCloudCover, chart.EveningStar, chart.ThreeBlackCrows, chart.BearishMarubozu} {
		if c.Bias() != chart.Bearish {
			t.Errorf("%s is bearish", c)
		}
	}
	if chart.Doji.Bias() != "" || chart.NoCandle.Bias() != "" {
		t.Error("a doji leans nowhere")
	}
}
