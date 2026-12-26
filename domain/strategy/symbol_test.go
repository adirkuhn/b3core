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

// TestSymbolOfPricesAnUntradedOptionByItsTimeValue: an option in the money
// often goes days without a trade, and its last close then belongs to an old
// price of the share. A call of strike 10 last traded at 41 with the share at
// 50, so with 1 of time value, is worth 31 when the share falls to 40, not 41.
func TestSymbolOfPricesAnUntradedOptionByItsTimeValue(t *testing.T) {
	d := func(day int) time.Time { return calendar.Date(2026, 12, day) }
	for _, tt := range []struct {
		name  string
		leg   strategy.Leg
		close float64
		spots [2]float64
		want  float64
	}{
		{"call in the money", strategy.Leg{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "X", Strike: 10, Quantity: 1}, 41, [2]float64{50, 40}, 31},
		{"call out of the money", strategy.Leg{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "X", Strike: 55, Quantity: 1}, 1, [2]float64{50, 45}, 1},
		{"put in the money", strategy.Leg{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "X", Strike: 50, Quantity: 1}, 10.5, [2]float64{40, 45}, 5.5},
		// A close below the intrinsic value has no time value to carry.
		{"close below the intrinsic", strategy.Leg{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "X", Strike: 10, Quantity: 1}, 39, [2]float64{50, 52}, 42},
		// No call is worth more than the share, no put more than its strike.
		{"call above the share", strategy.Leg{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "X", Strike: 1, Quantity: 1}, 60, [2]float64{50, 40}, 40},
		{"put above its strike", strategy.Leg{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "X", Strike: 20, Quantity: 1}, 19.5, [2]float64{2, 1}, 20},
	} {
		t.Run(tt.name, func(t *testing.T) {
			closes := []strategy.LegClose{{Ticker: "X", Date: d(14), Close: tt.close}}
			spots := map[time.Time]float64{d(14): tt.spots[0], d(15): tt.spots[1]}
			got := strategy.SymbolOf(strategy.Position{tt.leg}, closes, spots)
			if len(got) != 2 {
				t.Fatalf("got %+v", got)
			}
			if got[0].Legs[0] != tt.close || got[0].Untraded[0] {
				t.Errorf("the session of the trade keeps its close: %+v", got[0])
			}
			sign := 1.0
			if tt.leg.Side == strategy.Sell {
				sign = -1
			}
			if !near(got[1].Legs[0], tt.want) || !got[1].Untraded[0] || !near(got[1].Value, sign*tt.want) {
				t.Errorf("untraded: %+v, want %v", got[1], tt.want)
			}
		})
	}
}

// TestSymbolOfTellsADividendByTheCutOfTheStrike: on the ex-date the exchange
// cuts the strike of every option by the cash paid per share. A cut of a
// fifth or more is a split, not a dividend.
func TestSymbolOfTellsADividendByTheCutOfTheStrike(t *testing.T) {
	d := func(day int) time.Time { return calendar.Date(2026, 12, day) }
	legs := strategy.Position{
		{Side: strategy.Buy, Instrument: strategy.Stock, Ticker: "ABCD4", Price: 40, Quantity: 1},
		{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDL36", Strike: 36, Quantity: 1},
	}
	closes := []strategy.LegClose{
		{Ticker: "ABCDL36", Date: d(14), Close: 4.2, Strike: 36},
		{Ticker: "ABCDL36", Date: d(15), Close: 4.3, Strike: 36},
		{Ticker: "ABCDL36", Date: d(16), Close: 4.1, Strike: 35.2},
		{Ticker: "ABCDL36", Date: d(17), Close: 4.0, Strike: 35.2},
		{Ticker: "ABCDL36", Date: d(18), Close: 2.1, Strike: 17.6},
	}
	spots := map[time.Time]float64{d(14): 40, d(15): 40, d(16): 39.2, d(17): 39.1, d(18): 19.6}
	got := strategy.SymbolOf(legs, closes, spots)
	want := []float64{0, 0, 0.8, 0, 0}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if !near(got[i].Dividend, w) {
			t.Errorf("%s: dividend %v, want %v", got[i].Date.Format(time.DateOnly), got[i].Dividend, w)
		}
	}
}
