package strategy

import (
	"math"
	"testing"
)

var individual = Fees{Option: 0.00134, Stock: 0.0003, Box: 0.00039}

func TestChargesTakeTheRatesOfB3OnWhatIsTraded(t *testing.T) {
	call := func(side Side, strike, price float64) Leg {
		return Leg{Side: side, Instrument: Call, Strike: strike, Price: price, Quantity: 1}
	}
	put := func(side Side, strike, price float64) Leg {
		return Leg{Side: side, Instrument: Put, Strike: strike, Price: price, Quantity: 1}
	}
	rate := Position{{Side: Buy, Instrument: Stock, Price: 10, Quantity: 1}, call(Sell, 9, 1.2)}
	spread := Position{call(Buy, 10, 1), {Side: Sell, Instrument: Call, Strike: 11, Price: 0.4, Quantity: 2}}
	box := Position{call(Buy, 10.61, 0.43), call(Sell, 11.11, 0.15), put(Buy, 11.11, 0.29), put(Sell, 10.61, 0.08)}
	cases := []struct {
		name      string
		structure Structure
		legs      Position
		spot      float64
		entry, at float64
	}{
		{"the share at its price and the call at its premium", RateTrade, rate, 8, 10*0.0003 + 1.2*0.00134, 10*0.0003 + 1.2*0.00134},
		{"the call exercised sells the share at the strike", RateTrade, rate, 9.5, 10*0.0003 + 1.2*0.00134, 10*0.0003 + 1.2*0.00134 + 9*0.0003},
		{"every unit of a leg pays", CallBackspread, spread, 12, 1.8 * 0.00134, 1.8*0.00134 + 10*0.0003 + 2*11*0.0003},
		{"an option at the money is not exercised", CallBackspread, spread, 10, 1.8 * 0.00134, 1.8 * 0.00134},
		{"a box pays its own rate and nothing at the expiry", Box, box, 10.87, 0.95 * 0.00039, 0.95 * 0.00039},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			charges := individual.For(c.structure)
			if got := charges.Entry(c.legs); math.Abs(got-c.entry) > 1e-12 {
				t.Errorf("entry = %v, want %v", got, c.entry)
			}
			if got := charges.At(c.legs, c.spot); math.Abs(got-c.at) > 1e-12 {
				t.Errorf("at %v = %v, want %v", c.spot, got, c.at)
			}
		})
	}
	if got := (Fees{}).For(RateTrade).At(rate, 9.5); got != 0 {
		t.Errorf("no fees = %v, want 0", got)
	}
}

func TestReturnsAreNetOfTheCharges(t *testing.T) {
	stock := Leg{Side: Buy, Instrument: Stock, Price: 10, Quantity: 1}
	sold := Leg{Side: Sell, Instrument: Call, Strike: 9, Price: 1.2, Quantity: 1}
	legs := Position{stock, sold}
	charges := individual.For(RateTrade)
	r, ok := ReturnsOf(legs, 21, 0.15, charges)
	if !ok {
		t.Fatal("no returns")
	}
	// Exercised at 9: the profit is 9 - 8.8, less the fees of the entry and of the exercise.
	fees := 10*0.0003 + 1.2*0.00134 + 9*0.0003
	if math.Abs(r.Fees-fees) > 1e-12 {
		t.Errorf("fees = %v, want %v", r.Fees, fees)
	}
	capital := 8.8 + 10*0.0003 + 1.2*0.00134
	if math.Abs(r.Capital-capital) > 1e-12 {
		t.Errorf("capital = %v, want %v", r.Capital, capital)
	}
	if want := (0.2 - fees) / capital; math.Abs(r.Max-want) > 1e-12 {
		t.Errorf("max = %v, want %v", r.Max, want)
	}
	if r.MinProfit != nil {
		t.Errorf("a rate trade can lose, min profit = %v", *r.MinProfit)
	}
}

func TestABoxTellsItsLeastProfitAndLosesNothing(t *testing.T) {
	box := Position{
		{Side: Buy, Instrument: Call, Strike: 10.61, Price: 0.43, Quantity: 1},
		{Side: Sell, Instrument: Call, Strike: 11.11, Price: 0.15, Quantity: 1},
		{Side: Buy, Instrument: Put, Strike: 11.11, Price: 0.29, Quantity: 1},
		{Side: Sell, Instrument: Put, Strike: 10.61, Price: 0.08, Quantity: 1},
	}
	if loss, bounded := box.MaxLoss(); !bounded || loss != 0 {
		t.Errorf("max loss = %v %v, want 0: it gains at every price", loss, bounded)
	}
	r, ok := ReturnsOf(box, 16, 0.15, individual.For(Box))
	if !ok {
		t.Fatal("no returns")
	}
	entry := 0.95 * 0.00039
	if r.MinProfit == nil || math.Abs(*r.MinProfit-(0.01-entry)) > 1e-9 {
		t.Errorf("min profit = %v, want %v", r.MinProfit, 0.01-entry)
	}
	if math.Abs(r.Capital-(0.49+entry)) > 1e-12 {
		t.Errorf("capital = %v, want %v", r.Capital, 0.49+entry)
	}
	rate, ok := boxRate(box, 16/252.0, individual.For(Box))
	if want := math.Pow(0.5/(0.49+entry), 252.0/16) - 1; !ok || math.Abs(rate-want) > 1e-9 {
		t.Errorf("rate = %v, want %v", rate, want)
	}
}
