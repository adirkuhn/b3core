package strategy

import (
	"math"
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
	// Untraded tells the option legs that had no trade in the session, whose
	// price is then an estimate.
	Untraded []bool
}

// traded is the last trade of an option: its close and the spot of the
// share in that session.
type traded struct{ close, spot float64 }

// untradedPrice estimates an option that did not trade in a session. Its
// last close belongs to an old price of the share, often far off for an
// option deep in the money, so it keeps only the time value of that close
// over its intrinsic value of the session. No call is worth more than the
// share, and no put more than its strike.
func untradedPrice(l Leg, last traded, spot float64) float64 {
	timeValue := math.Max(last.close-l.valueAt(last.spot), 0)
	price := l.valueAt(spot) + timeValue
	switch l.Instrument {
	case Call:
		price = math.Min(price, spot)
	case Put:
		price = math.Min(price, l.Strike)
	}
	return price
}

// SymbolOf prices the legs in every session of the spots, from the first
// one in which every option leg has traded. An option that did not trade in
// a session takes its intrinsic value and the time value of its last trade.
// Share legs take the spot.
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

	last := map[string]traded{}
	var out []SymbolPoint
	for _, day := range days {
		spot := spots[day]
		for ticker, c := range byDay[day] {
			last[ticker] = traded{close: c, spot: spot}
		}
		value, priced := 0.0, true
		prices := make([]float64, 0, len(legs))
		untraded := make([]bool, len(legs))
		for i, l := range legs {
			price := spot
			if l.Instrument != Stock {
				trade, ok := last[l.Ticker]
				if !ok {
					priced = false
					break
				}
				price = trade.close
				if _, today := byDay[day][l.Ticker]; !today {
					price, untraded[i] = untradedPrice(l, trade, spot), true
				}
			}
			value += l.sign() * price
			prices = append(prices, price)
		}
		if priced {
			out = append(out, SymbolPoint{Date: day, Value: value, Spot: spot, Legs: prices, Untraded: untraded})
		}
	}
	return out
}
