package indicator_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/indicator"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

const tolerance = 1e-6

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > tolerance {
		t.Errorf("%s = %.6f, want %.6f", name, got, want)
	}
}

func bars(closes ...market.Points) []market.Bar {
	out := make([]market.Bar, len(closes))
	start := time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)
	for i, c := range closes {
		open := c
		if i > 0 {
			open = closes[i-1]
		}
		out[i] = market.Bar{Start: start.Add(time.Duration(i) * time.Minute), Frame: market.M1,
			Open: open, High: max(open, c) + 10, Low: min(open, c) - 10, Close: c, Volume: 10}
	}
	return out
}

func TestEMA(t *testing.T) {
	got := indicator.EMA([]float64{1, 2, 3, 4, 5}, 3)
	// The first value is the mean of three, then k = 2/(3+1) = 0.5.
	want := []float64{math.NaN(), math.NaN(), 2, 3, 4}
	for i := 2; i < len(want); i++ {
		near(t, "EMA", got[i], want[i])
	}
	if !math.IsNaN(got[0]) || !math.IsNaN(got[1]) {
		t.Errorf("EMA before the period = %v, want NaN", got[:2])
	}
	if got := indicator.EMA([]float64{1, 2}, 3); !math.IsNaN(got[1]) {
		t.Errorf("short EMA = %v, want NaN", got)
	}
}

func TestRSI(t *testing.T) {
	up := make([]float64, 20)
	for i := range up {
		up[i] = float64(i)
	}
	near(t, "RSI of a rise", indicator.RSI(up, 14), 100)

	// Equal moves up and down keep the RSI at 50.
	zigzag := []float64{10}
	for i := range 30 {
		zigzag = append(zigzag, zigzag[len(zigzag)-1]+float64(1-2*(i%2)))
	}
	if got := indicator.RSI(zigzag, 14); math.Abs(got-50) > 5 {
		t.Errorf("RSI of a zigzag = %.2f, want near 50", got)
	}
	if got := indicator.RSI(up[:10], 14); !math.IsNaN(got) {
		t.Errorf("short RSI = %v, want NaN", got)
	}
}

func TestMACD(t *testing.T) {
	flat := make([]float64, 40)
	for i := range flat {
		flat[i] = 100
	}
	m := indicator.MACD(flat)
	near(t, "MACD flat", m.Line, 0)
	near(t, "MACD signal flat", m.Signal, 0)

	rise := make([]float64, 60)
	for i := range rise {
		rise[i] = float64(i)
	}
	if m := indicator.MACD(rise); m.Line <= 0 || !m.Valid() {
		t.Errorf("MACD of a rise = %+v, want positive", m)
	}
	if m := indicator.MACD(rise[:20]); m.Valid() {
		t.Errorf("short MACD = %+v, want invalid", m)
	}
}

func TestATR(t *testing.T) {
	b := bars(100, 100, 100, 100, 100, 100)
	// Every bar ranges 20 points.
	near(t, "ATR", indicator.ATR(b, 5), 20)
	if got := indicator.ATR(b[:3], 5); !math.IsNaN(got) {
		t.Errorf("short ATR = %v, want NaN", got)
	}
}

func TestVWAP(t *testing.T) {
	b := []market.Bar{
		{High: 110, Low: 90, Close: 100, Volume: 1},  // typical 100
		{High: 130, Low: 110, Close: 120, Volume: 3}, // typical 120
	}
	near(t, "VWAP", indicator.VWAP(b), 115)
	if got := indicator.VWAP(nil); !math.IsNaN(got) {
		t.Errorf("VWAP of nothing = %v, want NaN", got)
	}
}

func TestSwings(t *testing.T) {
	hl := [][2]market.Points{{105, 95}, {115, 105}, {125, 115}, {115, 105}, {105, 95}, {95, 85}, {105, 95}, {115, 105}, {110, 100}}
	b := make([]market.Bar, len(hl))
	for i, x := range hl {
		b[i] = market.Bar{High: x[0], Low: x[1]}
	}
	highs, lows := indicator.Swings(b, 2)
	if len(highs) != 1 || highs[0].Price != 125 || highs[0].Index != 2 {
		t.Errorf("highs = %+v, want one at 125", highs)
	}
	if len(lows) != 1 || lows[0].Price != 85 || lows[0].Index != 5 {
		t.Errorf("lows = %+v, want one at 85", lows)
	}
}

func TestTheRSISeriesEndsAtTheRSI(t *testing.T) {
	values := []float64{10, 11, 12, 11, 13, 14, 13, 12, 15, 16, 15, 17, 18, 17, 19, 20, 18}
	series := indicator.RSISeries(values, 14)
	if len(series) != len(values) || !math.IsNaN(series[13]) {
		t.Fatalf("series = %v", series)
	}
	for i := 14; i < len(values); i++ {
		if want := indicator.RSI(values[:i+1], 14); math.Abs(series[i]-want) > 1e-9 {
			t.Errorf("series[%d] = %v, want %v", i, series[i], want)
		}
	}
}
