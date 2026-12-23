package portfolio_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/portfolio"
)

func day(m time.Month, d int) time.Time { return calendar.Date(2026, m, d) }

func TestAveragePriceFollowsTheReceita(t *testing.T) {
	moves := []portfolio.Movement{
		{Date: day(1, 5), Ticker: "ABCD4", Kind: portfolio.Buy, Quantity: 100, Price: 100_000}, // 10.00
		{Date: day(2, 5), Ticker: "ABCD4", Kind: portfolio.Buy, Quantity: 100, Price: 120_000}, // 12.00: average 11.00
		{Date: day(3, 5), Ticker: "ABCD4", Kind: portfolio.Sell, Quantity: 50, Price: 150_000}, // sells keep the average
		{Date: day(4, 5), Ticker: "ABCD4", Kind: portfolio.Dividend, Value: 250_000},           // income only
		{Date: day(5, 5), Ticker: "ABCD4", Kind: portfolio.Split, Quantity: 150},               // 150 → 300, same cost
		{Date: day(6, 5), Ticker: "ABCD4", Kind: portfolio.Bonus, Quantity: 30, Price: 40_000}, // at 4.00 each
		{Date: day(1, 9), Ticker: "WXYZ3", Kind: portfolio.Buy, Quantity: 10, Price: 500_000},
		{Date: day(2, 9), Ticker: "WXYZ3", Kind: portfolio.Sell, Quantity: 10, Price: 450_000},
	}
	got := portfolio.Consolidate(moves)
	if len(got) != 2 {
		t.Fatalf("positions = %+v", got)
	}
	a := got[0]
	// Cost: 150 × 11 = 1650, plus 30 × 4 = 120: 1770 over 330 shares.
	if a.Ticker != "ABCD4" || a.Quantity != 330 || a.Cost != 17_700_000 || a.Average != 53_636 || !a.FirstBuy.Equal(day(1, 5)) {
		t.Errorf("ABCD4 = %+v", a)
	}
	// Realised: 50 × (15 − 11) = 200. Income: 25.
	if a.Realised != 2_000_000 || a.Income != 250_000 || a.Incomplete {
		t.Errorf("ABCD4 results = %+v", a)
	}
	w := got[1]
	if w.Ticker != "WXYZ3" || w.Quantity != 0 || w.Cost != 0 || w.Realised != -500_000 {
		t.Errorf("WXYZ3 = %+v", w)
	}
}

func TestSellingMoreThanHeldIsIncomplete(t *testing.T) {
	got := portfolio.Consolidate([]portfolio.Movement{
		{Date: day(1, 5), Ticker: "ABCD4", Kind: portfolio.Buy, Quantity: 10, Price: 100_000},
		{Date: day(1, 6), Ticker: "ABCD4", Kind: portfolio.Sell, Quantity: 30, Price: 100_000},
	})
	if len(got) != 1 || got[0].Quantity != 0 || got[0].Cost != 0 || !got[0].Incomplete {
		t.Errorf("got %+v", got)
	}
}

func TestReverseSplitKeepsTheCost(t *testing.T) {
	got := portfolio.Consolidate([]portfolio.Movement{
		{Date: day(1, 5), Ticker: "ABCD4", Kind: portfolio.Buy, Quantity: 1000, Price: 10_000},
		{Date: day(2, 5), Ticker: "ABCD4", Kind: portfolio.ReverseSplit, Quantity: 900},
	})
	if got[0].Quantity != 100 || got[0].Cost != 10_000_000 || got[0].Average != 100_000 {
		t.Errorf("got %+v", got[0])
	}
}

func TestMovementsAreAppliedInDateOrder(t *testing.T) {
	// The sale comes first in the files, but the purchase happened before it.
	got := portfolio.Consolidate([]portfolio.Movement{
		{Date: day(2, 5), Ticker: "ABCD4", Kind: portfolio.Sell, Quantity: 10, Price: 120_000},
		{Date: day(1, 5), Ticker: "ABCD4", Kind: portfolio.Buy, Quantity: 10, Price: 100_000},
	})
	if got[0].Incomplete || got[0].Realised != 200_000 {
		t.Errorf("got %+v", got[0])
	}
}
