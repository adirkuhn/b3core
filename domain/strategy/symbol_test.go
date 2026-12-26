package strategy_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// TestSymbolOf: the net price of a structure per session, like a custom
// symbol of a trading platform, from the first session with every leg priced.
func TestSymbolOf(t *testing.T) {
	d := func(day int) time.Time { return calendar.Date(2026, 12, day) }
	legs := strategy.Position{
		{Side: strategy.Buy, Instrument: strategy.Stock, Ticker: "ABCD4", Price: 40, Quantity: 1},
		{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "ABCDX38", Strike: 38, Quantity: 1},
		{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDL42", Strike: 42, Quantity: 2},
	}
	closes := []strategy.LegClose{
		{Ticker: "ABCDX38", Date: d(14), Close: 1.0}, // before the call ever traded
		{Ticker: "ABCDL42", Date: d(15), Close: 0.5},
		{Ticker: "ABCDX38", Date: d(15), Close: 0.9},
		{Ticker: "ABCDL42", Date: d(17), Close: 0.6}, // the put did not trade: its last close counts
	}
	spots := map[time.Time]float64{d(14): 39, d(15): 40, d(16): 41, d(17): 42}
	got := strategy.SymbolOf(legs, closes, spots)
	want := []strategy.SymbolPoint{
		{Date: d(15), Value: 40 + 0.9 - 2*0.5, Spot: 40},
		{Date: d(16), Value: 41 + 0.9 - 2*0.5, Spot: 41},
		{Date: d(17), Value: 42 + 0.9 - 2*0.6, Spot: 42},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if !got[i].Date.Equal(want[i].Date) || !near(got[i].Value, want[i].Value) || got[i].Spot != want[i].Spot {
			t.Errorf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if l := got[2].Legs; !reflect.DeepEqual(l, []float64{42, 0.9, 0.6}) {
		t.Errorf("each leg has its own price: %v", l)
	}
	if got := strategy.SymbolOf(legs[1:], nil, spots); !reflect.DeepEqual(got, []strategy.SymbolPoint(nil)) {
		t.Errorf("no closes: %+v", got)
	}
}
