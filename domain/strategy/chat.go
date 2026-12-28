package strategy

import (
	"math"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// Structures of the chat of the course. See docs/design/chat-ideas.md.
const (
	// ITMGut sells a call and a put in the money, the call below the put, for
	// more than the distance between them, and buys a far call against a
	// rally. Within the strikes it keeps the difference.
	ITMGut Structure = "itm_gut"
	// CoveredGut is the gut whose put sold is covered by a put bought at the
	// strike of the call.
	CoveredGut Structure = "covered_gut"
	// LeveragedSeagull sells a put in the money and spends its premium on ten
	// bull call spreads above it.
	LeveragedSeagull Structure = "leveraged_seagull"
	// LockedSeagull is the leveraged seagull with a cheap put far below that
	// locks the put sold.
	LockedSeagull Structure = "locked_seagull"
	// TLAD sells two calls and two puts at the money in the month and buys one
	// of each at the strike in the next expiry, with a far call against a
	// rally.
	TLAD Structure = "tlad"
	// Atlas is the TLAD with its wings bought in the month.
	Atlas Structure = "atlas"
	// StrangleLongPut sells calls of the month near the money and buys 1.8
	// puts months away for each, with far calls against a rally.
	StrangleLongPut Structure = "strangle_long_put"
	// Box buys a bull call spread and a bear put spread on the same strikes:
	// it pays their distance at the expiry whatever the price, a loan at the
	// rate its cost tells.
	Box Structure = "box"
	// PMCC buys a deep call months away and sells a call of the month above
	// the price, as a covered call on a fraction of the money.
	PMCC Structure = "pmcc"
	// PMCP is the mirror with puts.
	PMCP Structure = "pmcp"
)

const (
	// A gut's wing, between its strikes, is from 2% to 6% of the price.
	gutMinWing, gutMaxWing = 0.02, 0.06
	// strangleCalls and stranglePuts are the 1.8 to 1 of a strangle long put.
	strangleCalls, stranglePuts = 5, 9
	// gutMinEdge is the least time value of a gut, as a share of its wing:
	// it is built only with fat premiums.
	gutMinEdge = 0.25
	// boxShare is the least share of the Selic that a box must lend at to
	// beat a deposit after its costs.
	boxShare = 1.02
	// pmccDelta is the delta of the deep option months away.
	pmccDelta = 0.80
)

// chatLines need the expiry months away.
func chatLines(structure Structure) bool {
	return structure == StrangleLongPut || structure == PMCC || structure == PMCP
}

// gutPair returns the call and the put in the money, no cheaper than their
// value in the money, whose credit beats their wing by the most per wing.
func (m menu) gutPair() (market.OptionQuote, market.OptionQuote, bool) {
	var call, put market.OptionQuote
	best := 0.0
	for _, c := range m.sorted(pricing.Call) {
		if c.Strike >= m.spot || c.Close < m.spot-c.Strike {
			continue
		}
		for _, p := range m.sorted(pricing.Put) {
			if p.Strike <= m.spot || p.Close < p.Strike-m.spot {
				continue
			}
			wing := p.Strike - c.Strike
			if wing < gutMinWing*m.spot-1e-9 || wing > gutMaxWing*m.spot+1e-9 {
				continue
			}
			if edge := (c.Close + p.Close - wing) / wing; edge > best {
				call, put, best = c, p, edge
			}
		}
	}
	return call, put, best >= gutMinEdge
}

func (m menu) itmGut() (Position, bool) {
	call, put, ok := m.gutPair()
	if !ok {
		return nil, false
	}
	tail, ok := m.find(Buy, pricing.Call, tailDelta, put.Strike, math.Inf(1))
	return Position{leg(Sell, call), leg(Sell, put), tail}, ok
}

func (m menu) coveredGut() (Position, bool) {
	call, put, ok := m.gutPair()
	if !ok {
		return nil, false
	}
	cover, ok1 := m.at(pricing.Put, call.Strike)
	tail, ok2 := m.find(Buy, pricing.Call, tailDelta, put.Strike, math.Inf(1))
	p := Position{leg(Sell, call), leg(Sell, put), leg(Buy, cover), tail}
	return p, ok1 && ok2 && p.Cost() < 0
}

// seagull sells a put in the money and buys ten bull call spreads from the
// price up, the nearest that the put pays for.
func (m menu) seagull(locked bool) (Position, bool) {
	sold, ok := m.find(Sell, pricing.Put, 0.60, m.spot, math.Inf(1))
	if !ok {
		return nil, false
	}
	var lock Leg
	if locked {
		if lock, ok = m.find(Buy, pricing.Put, tailDelta, 0, sold.Strike); !ok {
			return nil, false
		}
	}
	from := math.Max(m.spot, sold.Strike)
	for _, b := range m.sorted(pricing.Call) {
		if b.Strike < from {
			continue
		}
		if b.Strike-from > leveredGap*m.spot+1e-9 {
			break
		}
		cap, ok := m.above(pricing.Call, b.Strike, m.gap())
		if !ok || cap.Close >= b.Close {
			continue
		}
		p := Position{sold, legOf(Buy, b, leverage), legOf(Sell, cap, leverage)}
		if locked {
			p = append(p, lock)
		}
		if p.Cost() <= 0 {
			return p, true
		}
	}
	return nil, false
}

// tlad sells two calls and two puts at the money of the month and buys one
// of each at the strike in the next expiry, for a credit.
func (m menu) tlad(wings bool) (Position, bool) {
	if m.later == nil {
		return nil, false
	}
	for _, near := range m.byMoneyness(pricing.Call) {
		k := near.Strike
		nearPut, ok1 := m.at(pricing.Put, k)
		laterCall, ok2 := m.later.at(pricing.Call, k)
		laterPut, ok3 := m.later.at(pricing.Put, k)
		if !ok1 || !ok2 || !ok3 {
			continue
		}
		p := Position{legOf(Sell, near, 2), m.laterLeg(Buy, laterCall, 1), legOf(Sell, nearPut, 2), m.laterLeg(Buy, laterPut, 1)}
		if wings {
			up, ok1 := m.above(pricing.Call, k, wingGap*m.spot)
			down, ok2 := m.below(pricing.Put, k, wingGap*m.spot)
			if !ok1 || !ok2 {
				continue
			}
			p = append(p, leg(Buy, up), leg(Buy, down))
		} else {
			tail, ok := m.find(Buy, pricing.Call, tailDelta, k, math.Inf(1))
			if !ok {
				continue
			}
			p = append(p, tail)
		}
		if p.Cost() < 0 {
			return p, true
		}
	}
	return nil, false
}

func (m menu) strangleLongPut() (Position, bool) {
	if m.long == nil {
		return nil, false
	}
	call, ok1 := m.find(Sell, pricing.Call, 0.55, 0, math.Inf(1))
	// The put months away at the money is the one whose strike is nearest the
	// price: its delta is off by the drift of so long.
	put, ok2 := m.long.nearest(pricing.Put, m.spot)
	if !ok1 || !ok2 {
		return nil, false
	}
	tail, ok := m.find(Buy, pricing.Call, tailDelta, call.Strike, math.Inf(1))
	call.Quantity, tail.Quantity = strangleCalls, strangleCalls
	return Position{call, m.laterLeg(Buy, put, stranglePuts), tail}, ok
}

// nearest returns the option whose strike is nearest the price.
func (m menu) nearest(kind pricing.Kind, price float64) (market.OptionQuote, bool) {
	var best market.OptionQuote
	found := false
	for _, o := range m.sorted(kind) {
		if !found || math.Abs(o.Strike-price) < math.Abs(best.Strike-price) {
			best, found = o, true
		}
	}
	return best, found
}

// poorMans buys the deep option months away and sells one of the month out
// of the money.
func (m menu) poorMans(kind pricing.Kind) (Position, bool) {
	if m.long == nil {
		return nil, false
	}
	deep, ok := m.long.find(Buy, kind, m.tune.of("long_delta"), 0, math.Inf(1))
	if !ok {
		return nil, false
	}
	sold, ok := m.beyondPrice(kind)
	if !ok {
		return nil, false
	}
	return Position{m.laterLeg(Buy, deep.asQuote(*m.long), 1), sold}, true
}

// beyondPrice sells the option of the month about a third out of the money.
func (m menu) beyondPrice(kind pricing.Kind) (Leg, bool) {
	if kind == pricing.Put {
		return m.find(Sell, kind, 0.30, 0, m.spot)
	}
	return m.find(Sell, kind, 0.30, m.spot, math.Inf(1))
}

// box buys the call and sells the put below the price, sells the call and
// buys the put above it, when its cost lends at the Selic or more.
func (m menu) box() (Position, bool) {
	low, ok1 := m.atMost(pricing.Call, m.spot-2*m.gap())
	high, ok2 := m.above(pricing.Call, m.spot, 2*m.gap())
	if !ok1 || !ok2 {
		return nil, false
	}
	lowPut, ok3 := m.at(pricing.Put, low.Strike)
	highPut, ok4 := m.at(pricing.Put, high.Strike)
	if !ok3 || !ok4 {
		return nil, false
	}
	var p Position
	for _, l := range []struct {
		side Side
		o    market.OptionQuote
	}{{Buy, low}, {Sell, high}, {Buy, highPut}, {Sell, lowPut}} {
		booked, ok := atBook(l.side, l.o)
		if !ok {
			return nil, false
		}
		p = append(p, booked)
	}
	rate, ok := boxRate(p, m.years(), m.fees.For(Box))
	return p, ok && rate >= m.tune.of("least_cdi")*(math.Exp(m.riskFree)-1)
}

// atBook prices a leg at the offers left at the close: an option bought at
// the lowest ask, one sold at the highest bid. False without them.
func atBook(side Side, o market.OptionQuote) (Leg, bool) {
	price := o.Ask
	if side == Sell {
		price = o.Bid
	}
	if price == nil || *price <= 0 {
		return Leg{}, false
	}
	l := leg(side, o)
	l.Price = *price
	return l, true
}

// boxRate is the yearly rate at which a box lends: its cost and the fees of
// its entry grow to the distance between its strikes at the expiry.
func boxRate(p Position, years float64, charges Charges) (float64, bool) {
	if len(p) != 4 || years <= 0 {
		return 0, false
	}
	width, cost := p[1].Strike-p[0].Strike, p.Cost()+charges.Entry(p)
	if cost <= 0 || cost >= width {
		return 0, false
	}
	return math.Pow(width/cost, 1/years) - 1, true
}
