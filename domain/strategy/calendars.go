package strategy

import (
	"cmp"
	"math"
	"slices"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// Structures with two expiries: options of the near expiry are sold against
// options of a later one, which keep their time value when the near ones
// expire.
const (
	// DiagonalBooster holds the share, sells two near calls at the money and
	// buys a later call a gap in the money.
	DiagonalBooster Structure = "diagonal_booster"
	// HorizontalCallBooster holds the share, sells two near calls at the
	// money and buys a later call at the same strike.
	HorizontalCallBooster Structure = "horizontal_call_booster"
	// HorizontalPutBooster sells two near puts at the money and buys a later
	// put at the same strike.
	HorizontalPutBooster Structure = "horizontal_put_booster"
	// ReverseDiagonalBooster sells two near puts at the money and buys a
	// later put in the money that they pay for.
	ReverseDiagonalBooster Structure = "reverse_diagonal_booster"
	// TimeSlide is a slide whose bought put expires later.
	TimeSlide Structure = "time_slide"
	// SlideLeao buys a later put debit spread in the money and sells a near
	// put below it that pays for it.
	SlideLeao Structure = "slide_leao"
)

// The later expiry is about a month after the near one: at least two weeks,
// at most six months.
const (
	laterMinSessions     = 10
	laterTypicalSessions = 21
	laterMaxSessions     = 130
)

// twoExpiries lists the structures that need a later expiry.
func twoExpiries(structure Structure) bool {
	return slices.Contains([]Structure{DiagonalBooster, HorizontalCallBooster, HorizontalPutBooster,
		ReverseDiagonalBooster, TimeSlide, SlideLeao}, structure)
}

// callSide tells the two-expiry structures that sell calls: they are
// suggested near a ceiling. The others sell puts, near a floor.
func callSide(structure Structure) bool {
	return structure == DiagonalBooster || structure == HorizontalCallBooster
}

// withLater adds the menu of the later expiry.
func (m menu) withLater(s Situation, w window) menu {
	if later, ok := newMenu(s, m.sessions+int(w.nearest), m.sessions+int(w.typical), m.sessions+int(w.farthest)); ok {
		m.later = &later
	}
	return m
}

// laterLeg is an option of the later menu, valued at the near expiry.
func (m menu) laterLeg(side Side, o market.OptionQuote, quantity int) Leg {
	l := legOf(side, o, quantity)
	l.Later = &Later{Expiry: o.Expiry, Years: float64(calendar.SessionsBetween(m.expiry, o.Expiry)) / pricing.SessionsPerYear,
		Volatility: o.Valuation.Volatility, Rate: m.riskFree}
	return l
}

// at returns the option at exactly a strike.
func (m menu) at(kind pricing.Kind, strike float64) (market.OptionQuote, bool) {
	for _, o := range m.options {
		if o.Kind == kind && math.Abs(o.Strike-strike) < 1e-9 {
			return o, true
		}
	}
	return market.OptionQuote{}, false
}

// soldTwice sells two near options at the money.
func (m menu) soldTwice(kind pricing.Kind) (Leg, bool) {
	sold, ok := m.find(Sell, kind, 0.50, 0, math.Inf(1))
	sold.Quantity = 2
	return sold, ok && m.later != nil
}

// diagonalBooster pays at most the share of the distance between strikes
// for its options.
func (m menu) diagonalBooster(share float64) (Position, bool) {
	sold, ok := m.soldTwice(pricing.Call)
	if !ok {
		return nil, false
	}
	bought, ok := m.later.below(pricing.Call, sold.Strike, m.gap())
	if !ok || bought.Close-2*sold.Price > share*(sold.Strike-bought.Strike) {
		return nil, false
	}
	return Position{m.stock, sold, m.laterLeg(Buy, bought, 1)}, true
}

// horizontalBooster receives a credit for its options. Its strike is the
// one nearest to the money that trades in both expiries.
func (m menu) horizontalBooster(kind pricing.Kind) (Position, bool) {
	if m.later == nil {
		return nil, false
	}
	for _, near := range m.byMoneyness(kind) {
		bought, ok := m.later.at(kind, near.Strike)
		if !ok || bought.Close >= 2*near.Close {
			continue
		}
		p := Position{legOf(Sell, near, 2), m.laterLeg(Buy, bought, 1)}
		if kind == pricing.Call {
			p = append(Position{m.stock}, p...)
		}
		return p, true
	}
	return nil, false
}

// byMoneyness returns the options of a kind with a delta within the
// tolerance of one half, nearest to it first.
func (m menu) byMoneyness(kind pricing.Kind) []market.OptionQuote {
	off := func(o market.OptionQuote) float64 { return math.Abs(math.Abs(o.Valuation.Delta) - 0.5) }
	var out []market.OptionQuote
	for _, o := range m.options {
		if o.Kind == kind && off(o) <= deltaTolerance {
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, func(a, b market.OptionQuote) int { return cmp.Compare(off(a), off(b)) })
	return out
}

// reverseDiagonal buys the deepest later put that the two sold pay for.
func (m menu) reverseDiagonal() (Position, bool) {
	sold, ok := m.soldTwice(pricing.Put)
	if !ok {
		return nil, false
	}
	puts := m.later.sorted(pricing.Put)
	for i := len(puts) - 1; i >= 0; i-- {
		if o := puts[i]; o.Strike >= sold.Strike+m.gap()-1e-9 && o.Close <= 2*sold.Price {
			return Position{sold, m.laterLeg(Buy, o, 1)}, true
		}
	}
	return nil, false
}

// timeSlide buys the first later put in the money, sells the next near put
// down and another at or below the support. It may cost up to the share of
// the distance from the put bought to the lowest.
func (m menu) timeSlide(support, share float64) (Position, bool) {
	if m.later == nil {
		return nil, false
	}
	top, ok := m.later.above(pricing.Put, m.spot, 0)
	if !ok {
		return nil, false
	}
	middle, ok := m.below(pricing.Put, top.Strike, m.gap())
	if !ok {
		return nil, false
	}
	low, ok := m.atMost(pricing.Put, math.Min(support, middle.Strike-m.gap()))
	if !ok {
		return nil, false
	}
	p := Position{m.laterLeg(Buy, top, 1), leg(Sell, middle), leg(Sell, low)}
	return p, p.Cost() <= share*(top.Strike-low.Strike)
}

// slideLeao sells a near put below the later spread, at or below the
// support, for a credit.
func (m menu) slideLeao(support float64) (Position, bool) {
	if m.later == nil {
		return nil, false
	}
	top, ok := m.later.above(pricing.Put, m.spot, 0)
	if !ok {
		return nil, false
	}
	next, ok := m.later.below(pricing.Put, top.Strike, m.gap())
	if !ok {
		return nil, false
	}
	near, ok := m.atMost(pricing.Put, math.Min(support, math.Min(m.spot, next.Strike)-m.gap()))
	if !ok {
		return nil, false
	}
	p := Position{m.laterLeg(Buy, top, 1), m.laterLeg(Sell, next, 1), leg(Sell, near)}
	return p, p.Cost() <= 0
}
