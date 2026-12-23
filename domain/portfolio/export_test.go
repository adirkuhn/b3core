package portfolio_test

import (
	"testing"

	"github.com/adirkuhn/b3core/domain/portfolio"
)

func TestKeysCountEqualMovements(t *testing.T) {
	buy := portfolio.Movement{Date: day(1, 5), Ticker: "ABCD4", Kind: portfolio.Buy, Quantity: 100, Price: 100_000}
	first := portfolio.Export{Kind: portfolio.Trades, Lines: []portfolio.Line{{Row: 2, Movement: buy}, {Row: 3, Movement: buy}}}
	keys := first.Keyed()
	if keys[0].Key == keys[1].Key {
		t.Error("two equal purchases on a day are two")
	}
	// A later file starts with the same day: its rows have the same keys.
	other := buy
	other.Date = day(1, 6)
	second := portfolio.Export{Kind: portfolio.Trades, Lines: []portfolio.Line{{Row: 2, Movement: buy}, {Row: 3, Movement: buy}, {Row: 4, Movement: other}}}
	again := second.Keyed()
	if again[0].Key != keys[0].Key || again[1].Key != keys[1].Key || again[2].Key == keys[1].Key {
		t.Errorf("keys = %v, %v", keys, again)
	}
}
