// Package portfolio consolidates the shares a user holds from the files that
// B3 exports in its investor area.
package portfolio

import (
	"cmp"
	"math"
	"slices"
	"time"
)

// Price is a price per share in ten-thousandths of a real.
type Price int64

// PriceOf rounds a price in reais, and returns false when it is not one.
func PriceOf(reais float64) (Price, bool) {
	if !(reais >= 0 && reais <= 1_000_000) { // false for NaN
		return 0, false
	}
	return Price(math.Round(reais * scale)), true
}

// Reais returns the price in reais.
func (p Price) Reais() float64 { return float64(p) / scale }

// Money is an amount in ten-thousandths of a real.
type Money int64

// MoneyOf rounds an amount in reais, and returns false when it is not one.
func MoneyOf(reais float64) (Money, bool) {
	if !(math.Abs(reais) <= 1e11) { // false for NaN
		return 0, false
	}
	return Money(math.Round(reais * scale)), true
}

// Reais returns the amount in reais.
func (m Money) Reais() float64 { return float64(m) / scale }

const scale = 10_000

// Kind is what a movement does to a holding.
type Kind string

// The kinds.
const (
	Buy  Kind = "buy"
	Sell Kind = "sell"
	// Split adds shares at no cost ("desdobro").
	Split Kind = "split"
	// ReverseSplit removes shares at no cost ("grupamento").
	ReverseSplit Kind = "reverse_split"
	// Bonus adds shares at the cost per share that the company stated
	// ("bonificação"), which the Receita adds to the cost.
	Bonus Kind = "bonus"
	// Dividend, InterestOnEquity and Income pay money and leave the cost alone.
	Dividend         Kind = "dividend"
	InterestOnEquity Kind = "interest_on_equity"
	Income           Kind = "income"
)

// Valid reports whether the kind is known.
func (k Kind) Valid() bool {
	switch k {
	case Buy, Sell, Split, ReverseSplit, Bonus, Dividend, InterestOnEquity, Income:
		return true
	}
	return false
}

// adds reports whether the movement brings shares in, so that it is applied
// before the sales of the same day.
func (k Kind) adds() bool { return k == Buy || k == Split || k == Bonus }

// Movement is a line of an export. Quantity is in shares, Price per share
// and Value is the money paid out, for income.
type Movement struct {
	Date     time.Time
	Ticker   string
	Kind     Kind
	Quantity int64
	Price    Price
	Value    Money
}

// Position is what a user holds of one ticker, by the rules of the Receita:
// buys and bonus shares raise the cost, sales keep the average, and splits
// change only the number of shares. Fees are left out: the exports of B3 do
// not have them.
type Position struct {
	Ticker   string
	Quantity int64
	// Cost is the cost of the shares held, and Average the cost per share.
	Cost    Money
	Average Price
	// FirstBuy is the first purchase of the shares held since the position
	// was last empty.
	FirstBuy time.Time
	// Realised is the result of the sales against the average.
	Realised Money
	// Income sums up dividends, interest on equity and other income.
	Income Money
	// Incomplete means that more was sold than the files show bought: an
	// earlier file is missing.
	Incomplete bool
}

// Consolidate applies the movements in date order, the shares that come in
// before those that go out on the same day, and returns one position per
// ticker, sorted by ticker.
func Consolidate(moves []Movement) []Position {
	sorted := slices.Clone(moves)
	slices.SortStableFunc(sorted, func(a, b Movement) int {
		if c := a.Date.Compare(b.Date); c != 0 {
			return c
		}
		return boolOrder(b.Kind.adds(), a.Kind.adds())
	})
	byTicker := map[string]*Position{}
	for _, m := range sorted {
		p := byTicker[m.Ticker]
		if p == nil {
			p = &Position{Ticker: m.Ticker}
			byTicker[m.Ticker] = p
		}
		p.apply(m)
	}
	out := make([]Position, 0, len(byTicker))
	for _, p := range byTicker {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Position) int { return cmp.Compare(a.Ticker, b.Ticker) })
	return out
}

func boolOrder(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func (p *Position) apply(m Movement) {
	switch m.Kind {
	case Buy, Bonus:
		if p.Quantity == 0 && m.Kind == Buy {
			p.FirstBuy = m.Date
		}
		p.Quantity += m.Quantity
		p.Cost += Money(m.Quantity * int64(m.Price))
	case Split:
		p.Quantity += m.Quantity
	case ReverseSplit:
		p.Quantity = max(p.Quantity-m.Quantity, 0)
	case Sell:
		sold := m.Quantity
		if sold > p.Quantity {
			p.Incomplete, sold = true, p.Quantity
		}
		if sold > 0 {
			cost := Money(math.Round(float64(p.Cost) * float64(sold) / float64(p.Quantity)))
			p.Realised += Money(sold*int64(m.Price)) - cost
			p.Cost -= cost
			p.Quantity -= sold
		}
	case Dividend, InterestOnEquity, Income:
		p.Income += m.Value
	}
	if p.Quantity == 0 {
		p.Cost, p.Average, p.FirstBuy = 0, 0, time.Time{}
		return
	}
	p.Average = Price(math.Round(float64(p.Cost) / float64(p.Quantity)))
}
