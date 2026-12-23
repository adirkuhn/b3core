package journal_test

import (
	"errors"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/strategy"
)

var expiry = calendar.Date(2027, 1, 15)

// spread is a bull put spread: sell the 30 put, buy the 28 put.
func spread() strategy.Suggestion {
	s := suggestion()
	s.Expiry = expiry
	s.Legs = strategy.Position{
		{Side: strategy.Sell, Instrument: strategy.Put, Ticker: "ABCDM300", Strike: 30, Price: 1.2, Quantity: 1},
		{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "ABCDM280", Strike: 28, Price: 0.5, Quantity: 1},
	}
	return s
}

func price(reais float64) journal.Price {
	p, ok := journal.PriceOf(reais)
	if !ok {
		panic("bad price")
	}
	return p
}

func openSpread(t *testing.T) journal.Trade {
	t.Helper()
	trade, err := journal.OpenTrade(spread(), journal.Entry{Quantity: 100, Day: monday, Legs: []journal.LegEntry{
		{Ticker: "ABCDM300", Side: strategy.Sell, Quantity: 100, Price: price(1.25)},
		{Ticker: "ABCDM280", Side: strategy.Buy, Quantity: 100, Price: price(0.45)},
	}}, monday, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return trade
}

func TestPricesAreTenThousandths(t *testing.T) {
	if p, ok := journal.PriceOf(1.23456); !ok || p != 12346 || p.Reais() != 1.2346 {
		t.Errorf("price = %d, %v", p, ok)
	}
	for _, bad := range []float64{-0.01, 1_000_001} {
		if _, ok := journal.PriceOf(bad); ok {
			t.Errorf("%v is a price", bad)
		}
	}
}

func TestOpenWithLegs(t *testing.T) {
	trade := openSpread(t)
	if len(trade.Legs) != 2 || trade.Legs[0].Position != 1 || trade.Legs[1].Expiry != expiry || trade.Legs[0].Strike != 30 {
		t.Fatalf("legs = %+v", trade.Legs)
	}
	// 100 × 0.45 − 100 × 1.25 = −80 received, −0.80 per unit.
	if trade.EntryPrice != -0.8 {
		t.Errorf("entry = %v", trade.EntryPrice)
	}
}

func TestLegsMustMatchTheSuggestion(t *testing.T) {
	for name, legs := range map[string][]journal.LegEntry{
		"too few":     {{Ticker: "ABCDM300", Side: strategy.Sell, Quantity: 100, Price: 1}},
		"other side":  {{Ticker: "ABCDM300", Side: strategy.Buy, Quantity: 100, Price: 1}, {Ticker: "ABCDM280", Side: strategy.Buy, Quantity: 100, Price: 1}},
		"other one":   {{Ticker: "ABCDM310", Side: strategy.Sell, Quantity: 100, Price: 1}, {Ticker: "ABCDM280", Side: strategy.Buy, Quantity: 100, Price: 1}},
		"no quantity": {{Ticker: "ABCDM300", Side: strategy.Sell, Quantity: 0, Price: 1}, {Ticker: "ABCDM280", Side: strategy.Buy, Quantity: 100, Price: 1}},
	} {
		_, err := journal.OpenTrade(spread(), journal.Entry{Quantity: 100, Day: monday, Legs: legs}, monday, time.Now())
		if !errors.Is(err, journal.ErrInvalidLegs) && !errors.Is(err, journal.ErrInvalidQuantity) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestAdjustChangesTheNetEntry(t *testing.T) {
	trade := openSpread(t)
	err := trade.Adjust(journal.Adjustment{Quantity: 200, Day: tuesday, Notes: "fills", Legs: []journal.LegAdjustment{
		{Quantity: 200, Price: price(1.3)}, {Quantity: 200, Price: price(0.4)},
	}}, tuesday)
	if err != nil {
		t.Fatal(err)
	}
	if trade.EntryPrice != -0.9 || trade.Quantity != 200 || trade.OpenedOn != tuesday || trade.Notes != "fills" || trade.Legs[0].Quantity != 200 {
		t.Errorf("trade = %+v", trade)
	}
	if err := trade.Adjust(journal.Adjustment{Quantity: 1, Day: tuesday, Legs: []journal.LegAdjustment{{Quantity: 1, Price: 1}}}, tuesday); !errors.Is(err, journal.ErrInvalidLegs) {
		t.Errorf("one leg for two: %v", err)
	}
}

func TestAdjustATradeWithoutLegs(t *testing.T) {
	trade, err := journal.OpenTrade(suggestion(), journal.Entry{Quantity: 100, Price: -0.5, Day: monday}, monday, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := trade.Adjust(journal.Adjustment{Quantity: 50, Price: -0.6, Day: monday}, tuesday); err != nil || trade.EntryPrice != -0.6 || trade.Quantity != 50 {
		t.Errorf("trade = %+v, %v", trade, err)
	}
	if err := trade.Close(journal.Exit{Price: 0, Day: tuesday, Reason: journal.Manual}, tuesday); err != nil {
		t.Fatal(err)
	}
	if err := trade.Adjust(journal.Adjustment{Quantity: 50, Price: -0.6, Day: monday}, tuesday); !errors.Is(err, journal.ErrClosed) {
		t.Errorf("adjusted a closed trade: %v", err)
	}
}

func TestClosingTheLastLegClosesTheTrade(t *testing.T) {
	trade := openSpread(t)
	if err := trade.Close(journal.Exit{Price: 0, Day: tuesday, Reason: journal.Manual}, tuesday); !errors.Is(err, journal.ErrHasLegs) {
		t.Errorf("closed a trade with legs as a whole: %v", err)
	}
	closed, err := trade.CloseLeg(2, journal.LegExit{Price: price(0.1), Day: tuesday}, journal.Stop, tuesday)
	if err != nil || closed || trade.Exit != nil {
		t.Fatalf("closed = %v, %v, %+v", closed, err, trade.Exit)
	}
	if _, err := trade.CloseLeg(2, journal.LegExit{Price: price(0.1), Day: tuesday}, journal.Stop, tuesday); !errors.Is(err, journal.ErrLegClosed) {
		t.Errorf("closed a leg twice: %v", err)
	}
	if _, err := trade.CloseLeg(3, journal.LegExit{Day: tuesday}, journal.Stop, tuesday); !errors.Is(err, journal.ErrLegNotFound) {
		t.Errorf("closed a missing leg: %v", err)
	}
	day := calendar.Date(2026, 12, 23)
	closed, err = trade.CloseLeg(1, journal.LegExit{Price: price(0.3), Day: day}, journal.Target, day)
	if err != nil || !closed || trade.Exit == nil || trade.Exit.Day != day || trade.Exit.Reason != journal.Target {
		t.Fatalf("closed = %v, %v, %+v", closed, err, trade.Exit)
	}
	// Exit: 100 × 0.10 − 100 × 0.30 = −20, −0.20 per unit; profit 60.
	if profit, _ := trade.Profit(); trade.Exit.Price != -0.2 || profit < 59.999 || profit > 60.001 {
		t.Errorf("exit = %v, profit = %v", trade.Exit.Price, profit)
	}
	if v := trade.Value(nil); v.Realised != 600000 || v.Open == nil || *v.Open != 0 {
		t.Errorf("value = %+v", v)
	}
}

func TestDustOnlyFromTheExpiry(t *testing.T) {
	trade := openSpread(t)
	if _, err := trade.CloseLeg(2, journal.LegExit{Dust: true}, journal.Expiry, tuesday); !errors.Is(err, journal.ErrInvalidDay) {
		t.Errorf("dust before the expiry: %v", err)
	}
	later := calendar.Date(2027, 1, 18)
	if _, err := trade.CloseLeg(2, journal.LegExit{Dust: true, Price: price(1)}, journal.Expiry, later); err != nil {
		t.Fatal(err)
	}
	leg := trade.Legs[1]
	if leg.Exit.Price != 0 || leg.Exit.Day != expiry || !leg.Exit.Dust {
		t.Errorf("dust = %+v", leg.Exit)
	}
}

func TestReopenALeg(t *testing.T) {
	trade := openSpread(t)
	for _, n := range []int{1, 2} {
		if _, err := trade.CloseLeg(n, journal.LegExit{Price: price(0.2), Day: tuesday}, journal.Manual, tuesday); err != nil {
			t.Fatal(err)
		}
	}
	if err := trade.ReopenLeg(1); err != nil || trade.Exit != nil || trade.Legs[0].Exit != nil {
		t.Fatalf("reopened = %v, %+v", err, trade)
	}
	if err := trade.ReopenLeg(1); !errors.Is(err, journal.ErrLegOpen) {
		t.Errorf("reopened an open leg: %v", err)
	}
}

func TestValueMarksTheOpenLegs(t *testing.T) {
	trade := openSpread(t)
	if _, err := trade.CloseLeg(2, journal.LegExit{Price: price(0.1), Day: tuesday}, journal.Stop, tuesday); err != nil {
		t.Fatal(err)
	}
	if v := trade.Value(map[journal.Contract]journal.Mark{}); v.Open != nil {
		t.Errorf("open value without a mark: %+v", v)
	}
	marks := map[journal.Contract]journal.Mark{{Ticker: "ABCDM300", Expiry: expiry}: {Price: price(0.9), Day: tuesday}}
	v := trade.Value(marks)
	// Realised: 100 × (0.10 − 0.45) = −35. Open: −100 × (0.90 − 1.25) = 35.
	if v.Realised != -350000 || v.Open == nil || *v.Open != 350000 {
		t.Errorf("value = %+v", v)
	}
	if got := trade.Contracts(); len(got) != 1 || got[0].Ticker != "ABCDM300" {
		t.Errorf("instruments = %+v", got)
	}
}
