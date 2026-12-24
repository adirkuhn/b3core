package chart

import (
	"math"
	"testing"
	"time"
)

// flat returns n sessions closing at 100, with a range of one, and an RSI of
// the given value on each of them.
func flat(n int, value float64) ([]Bar, []float64) {
	bars := make([]Bar, n)
	values := make([]float64, n)
	for i := range bars {
		bars[i] = Bar{Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i), Open: 100, High: 101, Low: 99, Close: 100}
		values[i] = value
	}
	return bars, values
}

func only(setups []Setup, name SetupName) []Setup {
	var out []Setup
	for _, s := range setups {
		if s.Name == name {
			out = append(out, s)
		}
	}
	return out
}

func TestRSISeriesEndsWithTheRSI(t *testing.T) {
	bars := make([]Bar, 40)
	for i := range bars {
		c := 100 + 5*math.Sin(float64(i)/3)
		bars[i] = Bar{Close: c, Open: c, High: c, Low: c}
	}
	got := rsiSeries(bars)
	if len(got) != len(bars) || !math.IsNaN(got[period-1]) || math.IsNaN(got[period]) || math.Abs(got[len(got)-1]-*rsi(bars)) > 1e-9 {
		t.Errorf("series = %v, rsi = %v", got, *rsi(bars))
	}
}

// The RSI breaks the line of its last two falling highs while the price is
// still below the highs of the same stretch.
func TestRSIBreaksOutBeforeThePrice(t *testing.T) {
	for name, tc := range map[string]struct {
		up        bool
		close     float64
		confirm   float64
		want      bool
		confirmed bool
	}{
		"early up":          {up: true, close: 100, want: true},
		"early up, broken":  {up: true, close: 100, confirm: 111, want: true, confirmed: true},
		"price broke first": {up: true, close: 111, want: false},
		"early down":        {up: false, close: 100, want: true},
		"early down, broke": {up: false, close: 100, confirm: 89, want: true, confirmed: true},
		"price fell first":  {up: false, close: 89, want: false},
	} {
		// The line falls from 70 to 60 in 15 sessions, to 50 at session 40.
		base, first, second, after := 40.0, 70.0, 60.0, 55.0
		if !tc.up {
			base, first, second, after = 60, 30, 40, 45
		}
		bars, values := flat(60, base)
		values[10], values[25], values[40] = first, second, after
		if tc.up {
			bars[10].High, bars[25].High = 110, 105
		} else {
			bars[10].Low, bars[25].Low = 90, 95
		}
		bars[40].Close = tc.close
		if tc.confirm != 0 {
			bars[45].Close = tc.confirm
		}
		got := only(earlyBreakouts(bars, values), RSIEarlyBreakout)
		if !tc.want {
			if len(got) != 0 {
				t.Errorf("%s: got %+v", name, got)
			}
			continue
		}
		direction, level, status := Bullish, 110.0, SetupPending
		if !tc.up {
			direction, level = Bearish, 90
		}
		if tc.confirmed {
			status = SetupConfirmed
		}
		if len(got) != 1 || !got[0].Date.Equal(bars[40].Date) || got[0].Direction != direction || got[0].Level == nil ||
			*got[0].Level != level || got[0].Status != status || got[0].Line == nil ||
			!got[0].Line.From.Date.Equal(bars[10].Date) || !got[0].Line.To.Date.Equal(bars[40].Date) || math.Abs(got[0].Line.To.Price-50) > 1e-9 {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestRSIBreakoutNeedsTwoHighs(t *testing.T) {
	bars, values := flat(60, 40)
	values[10], values[40] = 70, 55
	if got := earlyBreakouts(bars, values); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
	// Highs too far apart do not make a line.
	far := 11 + maxPivotGap
	bars, values = flat(far+30, 40)
	values[10], values[far], values[far+15] = 70, 60, 59
	if got := earlyBreakouts(bars, values); len(got) != 0 {
		t.Errorf("far apart: got %+v", got)
	}
}

// A higher high of the price with a lower high of the RSI is a bearish
// divergence, known once the second high is a pivot.
func TestRSIDivergesFromThePrice(t *testing.T) {
	for name, tc := range map[string]struct {
		bearish   bool
		rsiSecond float64
		confirm   float64
		want      bool
		confirmed bool
	}{
		"bearish":           {bearish: true, rsiSecond: 60, want: true},
		"bearish, broken":   {bearish: true, rsiSecond: 60, confirm: 94, want: true, confirmed: true},
		"bearish, rsi high": {bearish: true, rsiSecond: 75, want: false},
		"bullish":           {bearish: false, rsiSecond: 40, want: true},
		"bullish, broken":   {bearish: false, rsiSecond: 40, confirm: 106, want: true, confirmed: true},
		"bullish, rsi low":  {bearish: false, rsiSecond: 25, want: false},
	} {
		first := 70.0
		if !tc.bearish {
			first = 30
		}
		bars, values := flat(50, 50)
		values[10], values[25] = first, tc.rsiSecond
		if tc.bearish {
			bars[10].High, bars[25].High, bars[18].Low = 110, 112, 95
		} else {
			bars[10].Low, bars[25].Low, bars[18].High = 90, 88, 105
		}
		if tc.confirm != 0 {
			bars[33].Close = tc.confirm
		}
		got := only(divergences(bars, values), RSIDivergence)
		if !tc.want {
			if len(got) != 0 {
				t.Errorf("%s: got %+v", name, got)
			}
			continue
		}
		direction, level, status := Bearish, 95.0, SetupPending
		if !tc.bearish {
			direction, level = Bullish, 105
		}
		if tc.confirmed {
			status = SetupConfirmed
		}
		if len(got) != 1 || !got[0].Date.Equal(bars[25+PivotBars].Date) || got[0].Direction != direction ||
			got[0].Level == nil || *got[0].Level != level || got[0].Status != status || got[0].Line == nil ||
			got[0].Line.To.Price != tc.rsiSecond {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

// The confirmation keeps the session whose close went beyond the level.
func TestABreakoutKnowsWhenItWasConfirmed(t *testing.T) {
	bars, values := flat(60, 40)
	values[10], values[25], values[40] = 70, 60, 55
	bars[10].High, bars[25].High = 110, 105
	bars[44].Close, bars[46].Close = 111, 112
	got := earlyBreakouts(bars, values)
	if len(got) != 1 || got[0].Status != SetupConfirmed || got[0].ConfirmedOn == nil || !got[0].ConfirmedOn.Equal(bars[44].Date) {
		t.Fatalf("got %+v", got)
	}
	pending := earlyBreakouts(bars[:44], values[:44])
	if len(pending) != 1 || pending[0].Status != SetupPending || pending[0].ConfirmedOn != nil {
		t.Errorf("pending: got %+v", pending)
	}
}

// RSIBreakouts finds the early breakouts of a series of prices.
func TestRSIBreakoutsReadThePrices(t *testing.T) {
	bars := make([]Bar, 120)
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	price := 100.0
	for i := range bars {
		// Two falling rallies, then a sharp rise that stays below the first high.
		switch {
		case i < 30:
			price -= 0.3
		case i < 40:
			price += 1.5
		case i < 60:
			price -= 1
		case i < 66:
			price += 1.2
		case i < 90:
			price -= 0.8
		default:
			price += 0.6
		}
		bars[i] = Bar{Date: day.AddDate(0, 0, i), Open: price, High: price + 0.5, Low: price - 0.5, Close: price}
	}
	want := earlyBreakouts(bars, rsiSeries(bars))
	if got := RSIBreakouts(bars); len(got) != len(want) {
		t.Errorf("RSIBreakouts() = %+v, want %+v", got, want)
	}
}
