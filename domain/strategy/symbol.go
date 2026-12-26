package strategy

import (
	"slices"
	"time"
)

// LegClose is the close of an option leg in a session.
type LegClose struct {
	Ticker string
	Date   time.Time
	Close  float64
}

// SymbolPoint is the net price of a structure in a session: positive when
// it costs, negative when it pays, like the custom symbols of trading
// platforms.
type SymbolPoint struct {
	Date  time.Time
	Value float64
	// Spot is the close of the asset.
	Spot float64
	// Legs are the closes of each leg, in the order of the position.
	Legs []float64
}

// SymbolOf prices the legs in every session of the spots, from the first
// one in which every option leg has traded. An option that did not trade in
// a session keeps its last close. Share legs take the spot.
func SymbolOf(legs Position, closes []LegClose, spots map[time.Time]float64) []SymbolPoint {
	byDay := map[time.Time]map[string]float64{}
	for _, c := range closes {
		if byDay[c.Date] == nil {
			byDay[c.Date] = map[string]float64{}
		}
		byDay[c.Date][c.Ticker] = c.Close
	}
	days := make([]time.Time, 0, len(spots))
	for d := range spots {
		days = append(days, d)
	}
	slices.SortFunc(days, func(a, b time.Time) int { return a.Compare(b) })

	last := map[string]float64{}
	var out []SymbolPoint
	for _, day := range days {
		for ticker, c := range byDay[day] {
			last[ticker] = c
		}
		value, priced := 0.0, true
		prices := make([]float64, 0, len(legs))
		for _, l := range legs {
			price, ok := spots[day], true
			if l.Instrument != Stock {
				price, ok = last[l.Ticker]
			}
			if !ok {
				priced = false
				break
			}
			value += l.sign() * price
			prices = append(prices, price)
		}
		if priced {
			out = append(out, SymbolPoint{Date: day, Value: value, Spot: spots[day], Legs: prices})
		}
	}
	return out
}
