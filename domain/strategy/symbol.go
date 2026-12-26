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
	// Strike is the strike of that session, cut by the exchange on each
	// ex-date; zero when unknown.
	Strike float64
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
	// Dividend is the cash paid per share whose ex-date is this session, as
	// told by the cut of the strikes of the legs.
	Dividend float64
}

// splitCut is the share of a strike from which a cut is a split, not cash.
const splitCut = 0.2

// dividendOf is the cut of a strike, when it is one of a dividend.
func dividendOf(before, after float64) float64 {
	if before <= 0 || after <= 0 {
		return 0
	}
	if cut := before - after; cut > 1e-9 && cut < splitCut*before {
		return cut
	}
	return 0
}

// traded is the last trade of an option: its close and the spot of the
// share in that session.
type traded struct{ close, spot, strike float64 }

// untradedPrice estimates an option that did not trade in a session. Its
// last close belongs to an old price of the share, often far off for an
// option deep in the money, so it keeps only the time value of that close
// over its intrinsic value of the session. No call is worth more than the
// share, and no put more than its strike.
func untradedPrice(l Leg, last traded, spot float64) float64 {
	if last.strike > 0 {
		l.Strike = last.strike
	}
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
// Share legs take the spot. A cut of the strike of a leg tells a dividend.
func SymbolOf(legs Position, closes []LegClose, spots map[time.Time]float64) []SymbolPoint {
	type quote struct{ close, strike float64 }
	byDay := map[time.Time]map[string]quote{}
	for _, c := range closes {
		if byDay[c.Date] == nil {
			byDay[c.Date] = map[string]quote{}
		}
		byDay[c.Date][c.Ticker] = quote{close: c.Close, strike: c.Strike}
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
		dividend := 0.0
		for ticker, c := range byDay[day] {
			if prev, ok := last[ticker]; ok {
				dividend = math.Max(dividend, dividendOf(prev.strike, c.strike))
			}
			if c.strike <= 0 {
				c.strike = last[ticker].strike
			}
			last[ticker] = traded{close: c.close, spot: spot, strike: c.strike}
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
			out = append(out, SymbolPoint{Date: day, Value: value, Spot: spot, Legs: prices, Untraded: untraded, Dividend: dividend})
		}
	}
	return out
}
