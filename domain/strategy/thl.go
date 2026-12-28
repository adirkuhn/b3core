package strategy

import (
	"math"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

const (
	// THL, the trava horizontal de linha, buys a call four to six months away
	// and sells the call of the month at the same strike, each month again.
	THL Structure = "thl"
	// THLMesh is a mesh of THLs: one at the money and one about a standard
	// deviation of the month to each side, so that it earns wherever the
	// price stays within the band.
	THLMesh Structure = "thl_mesh"
	// THLStraddle sells a put and a call of the month at the money to pay
	// for the long call at the same strike.
	THLStraddle Structure = "thl_straddle"
	// THLStrangle sells a put below and a call above the price, and buys the
	// long call at the strike of the call sold.
	THLStrangle Structure = "thl_strangle"
)

// The long call of a THL is four to six months away.
const (
	longMinSessions     = 80
	longTypicalSessions = 105
	longMaxSessions     = 130
	// strangleDelta is the delta of the options a financed THL sells apart.
	strangleDelta = 0.30
	// bandDeviations is how many standard deviations of the month the band
	// of a THL spans to each side of the price.
	bandDeviations = 2
)

// lineStructures lists the THLs, which need a long expiry.
func lineStructures(structure Structure) bool {
	return structure == THL || structure == THLMesh || structure == THLStraddle || structure == THLStrangle
}

// withLong adds the menu of the long expiry of a THL.
func (m menu) withLong(s Situation, w window) menu {
	if long, ok := newMenu(s, int(w.nearest), int(w.typical), int(w.farthest)); ok && long.expiry.After(m.expiry) {
		m.long = &long
	}
	return m
}

// line sells a call of the month and buys the long call at its strike.
func (m menu) line(near market.OptionQuote) (Position, bool) {
	if m.long == nil {
		return nil, false
	}
	long, ok := m.long.at(pricing.Call, near.Strike)
	if !ok || long.Close <= near.Close {
		return nil, false
	}
	return Position{legOf(Sell, near, 1), m.laterLeg(Buy, long, 1)}, true
}

// atTheMoney is the line whose strike is nearest to the price.
func (m menu) atTheMoney() (Position, bool) {
	return m.lineNear(m.spot, 0, math.Inf(1))
}

// deviation is one standard deviation of the share up to the near expiry,
// as a factor of the price.
func (m menu) deviation() float64 { return m.volatility * math.Sqrt(m.years()) }

// mesh adds a line about a standard deviation below and one above the one at
// the money.
func (m menu) mesh() (Position, bool) {
	middle, ok := m.atTheMoney()
	if !ok {
		return nil, false
	}
	strike := middle[0].Strike
	low, ok1 := m.lineNear(m.spot*math.Exp(-m.deviation()), 0, strike)
	high, ok2 := m.lineNear(m.spot*math.Exp(m.deviation()), strike, math.Inf(1))
	if !ok1 || !ok2 {
		return nil, false
	}
	return append(append(low, middle...), high...), true
}

// lineNear is the line whose strike, strictly between the bounds, is nearest
// to a price.
func (m menu) lineNear(price, above, below float64) (Position, bool) {
	var best Position
	for _, o := range m.options {
		if o.Kind != pricing.Call || o.Strike <= above || o.Strike >= below {
			continue
		}
		if best != nil && math.Abs(o.Strike-price) >= math.Abs(best[0].Strike-price) {
			continue
		}
		if p, ok := m.line(o); ok {
			best = p
		}
	}
	return best, best != nil
}

// financedStraddle sells the put at the strike of the line at the money.
func (m menu) financedStraddle() (Position, bool) {
	line, ok := m.atTheMoney()
	if !ok {
		return nil, false
	}
	put, ok := m.at(pricing.Put, line[0].Strike)
	return Position{line[0], legOf(Sell, put, 1), line[1]}, ok
}

// financedStrangle sells a put below the price and a line above it.
func (m menu) financedStrangle() (Position, bool) {
	put, ok := m.find(Sell, pricing.Put, m.tune.of("sold_delta"), 0, m.spot)
	if !ok {
		return nil, false
	}
	call, ok := m.find(Sell, pricing.Call, m.tune.of("sold_delta"), m.spot, math.Inf(1))
	if !ok {
		return nil, false
	}
	line, ok := m.line(call.asQuote(m))
	if !ok {
		return nil, false
	}
	return Position{line[0], put, line[1]}, true
}

// band is the range of prices bandDeviations standard deviations of the
// month around the price, where a THL is rolled each month.
func (m menu) band() (float64, float64) {
	d := bandDeviations * m.deviation()
	return m.spot * math.Exp(-d), m.spot * math.Exp(d)
}
