package chart_test

import (
	"testing"

	"github.com/adirkuhn/b3core/domain/chart"
)

// quiet builds 40 sessions that close at 100 and 101 in turn, then the given
// sessions. Each one is open, high, low, close.
func quiet(sessions ...[4]float64) []chart.Bar {
	out := bars(40, func(i int) float64 { return 100 + float64(i%2) })
	for _, s := range sessions {
		last := out[len(out)-1]
		out = append(out, chart.Bar{Date: last.Date.AddDate(0, 0, 1), Open: s[0], High: s[1], Low: s[2], Close: s[3]})
	}
	return out
}

func TestBollingerReentry(t *testing.T) {
	fall := [4]float64{100, 100.1, 93.9, 94}
	rise := [4]float64{101, 107.1, 100.9, 107}
	for _, tc := range []struct {
		name string
		bars []chart.Bar
		want []chart.Direction
	}{
		{"a strong candle back above the lower band", quiet(fall, [4]float64{94.3, 97.6, 94.2, 97.5}), []chart.Direction{chart.Bullish}},
		{"a strong candle back below the upper band", quiet(rise, [4]float64{106.7, 106.8, 103.4, 103.5}), []chart.Direction{chart.Bearish}},
		{"a huge candle", quiet(fall, [4]float64{94.3, 99.6, 94.2, 99.5}), nil},
		{"a candle against the turn", quiet(fall, [4]float64{98, 98.1, 97.3, 97.5}), nil},
		{"an indecisive candle", quiet(fall, [4]float64{97.4, 98.5, 94.5, 97.5}), nil},
		{"a close still outside", quiet(fall, [4]float64{93.5, 95.1, 93.4, 95}), nil},
		{"no close outside before", quiet([4]float64{99, 100.1, 98.9, 100}), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := chart.Setups(tc.bars)
			if len(got) != len(tc.want) {
				t.Fatalf("setups = %+v, want %v", got, tc.want)
			}
			for i, s := range got {
				if s.Name != chart.BollingerReentry || s.Direction != tc.want[i] || !s.Date.Equal(tc.bars[len(tc.bars)-1].Date) {
					t.Errorf("setup = %+v, want %s on the last session", s, tc.want[i])
				}
			}
		})
	}
}

func TestSetupsKeepTheLatest(t *testing.T) {
	var sessions [][4]float64
	for range 12 {
		sessions = append(sessions, [4]float64{100, 100.1, 93.9, 94}, [4]float64{94.3, 97.6, 94.2, 97.5})
		for i := range 20 {
			c := 100 + float64(i%2)
			sessions = append(sessions, [4]float64{c, c + 0.3, c - 0.3, c})
		}
	}
	got := chart.Setups(quiet(sessions...))
	if len(got) != chart.MaxSetups {
		t.Fatalf("got %d setups, want %d", len(got), chart.MaxSetups)
	}
	for i := 1; i < len(got); i++ {
		if !got[i].Date.After(got[i-1].Date) {
			t.Errorf("setups out of order: %v then %v", got[i-1].Date, got[i].Date)
		}
	}
}
