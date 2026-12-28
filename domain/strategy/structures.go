package strategy

import (
	"math"
	"slices"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// Structures of the third batch, from the same courses. Each builder returns
// false when the chain has nothing that fits its rule. See
// docs/design/strategy-rules.md.
const (
	// Sigo sells a put near the money and spends its premium on bull call
	// spreads, for nothing or a credit.
	Sigo Structure = "sigo"
	// BrokenWingPut buys a put, sells two lower and buys one lower still,
	// closer: a bearish butterfly that loses at most its cost.
	BrokenWingPut Structure = "broken_wing_put"
	// EquityButterfly holds the share, sells two calls and buys one above.
	EquityButterfly Structure = "equity_butterfly"
	// CoveredStrangle holds the share and sells a call above and a put below.
	CoveredStrangle Structure = "covered_strangle"
	// CoveredStraddle holds the share and sells a call and a put at the money.
	CoveredStraddle Structure = "covered_straddle"
	// Slide buys a put in the money, sells one nearby and sells another at
	// the support to pay for them.
	Slide Structure = "slide"
	// MonsterSlide sells a call near the money, buys ten bull call spreads
	// above it and a far call against a rally past them.
	MonsterSlide Structure = "monster_slide"
	// PutBackspread, the bearish Boi, sells one put near the money and buys
	// two below it. It loses most at the bought strike and gains without
	// limit, down to zero, on a strong fall.
	PutBackspread Structure = "put_backspread"
	// Fence holds the share, buys a put near the money and pays for it by
	// selling a put below and a call above: the share is protected from the
	// first put down to the second, and gains up to the call.
	Fence Structure = "fence"
	// LeveragedFence sells a call in the money, buys ten bear put spreads
	// below and a far call against a rally.
	LeveragedFence Structure = "leveraged_fence"
	// Hexabox is a slide of puts below and one of calls above, with a far
	// call so that a rally cannot lose without limit.
	Hexabox Structure = "hexabox"
	// BoosterVertical holds the share, buys a call in the money and sells two
	// near the money.
	BoosterVertical Structure = "booster_vertical"
	// BoosterReverse buys a put above the money and sells two at the money.
	BoosterReverse Structure = "booster_reverse"
)

const (
	// minGap is the narrowest distance between two strikes of a structure,
	// as a share of the price: closer strikes earn too little for the costs.
	minGap = 0.01
	// wingGap is the distance between the put bought and the two sold of a
	// broken wing.
	wingGap = 0.04
	// leveredGap is the farthest the spreads of a Monster Slide or a fence
	// start from the option sold, as a share of the price.
	leveredGap = 0.05
	// leverage is the number of spreads for each option sold.
	leverage = 10
	// tailDelta is the delta of the far call that caps a rally.
	tailDelta = 0.03
	// maxSigoSpreads keeps a cheap spread from turning a SIGO into a bet.
	maxSigoSpreads = 10
)

// sorted returns the options of a kind by strike, lowest first.
func (m menu) sorted(kind pricing.Kind) []market.OptionQuote {
	var out []market.OptionQuote
	for _, o := range m.options {
		if o.Kind == kind {
			out = append(out, o)
		}
	}
	slices.SortFunc(out, func(a, b market.OptionQuote) int { return int(math.Copysign(1, a.Strike-b.Strike)) })
	return out
}

// above returns the first option at least gap above the strike.
func (m menu) above(kind pricing.Kind, strike, gap float64) (market.OptionQuote, bool) {
	for _, o := range m.sorted(kind) {
		if o.Strike >= strike+gap-1e-9 && o.Strike > strike {
			return o, true
		}
	}
	return market.OptionQuote{}, false
}

// below returns the first option at least gap below the strike.
func (m menu) below(kind pricing.Kind, strike, gap float64) (market.OptionQuote, bool) {
	options := m.sorted(kind)
	for i := len(options) - 1; i >= 0; i-- {
		if o := options[i]; o.Strike <= strike-gap+1e-9 && o.Strike < strike {
			return o, true
		}
	}
	return market.OptionQuote{}, false
}

// atMost returns the highest option at or below the strike.
func (m menu) atMost(kind pricing.Kind, strike float64) (market.OptionQuote, bool) {
	return m.below(kind, math.Nextafter(strike, math.Inf(1)), 0)
}

func legOf(side Side, o market.OptionQuote, quantity int) Leg {
	l := leg(side, o)
	l.Quantity = quantity
	return l
}

func (m menu) gap() float64 { return minGap * m.spot }

// sigo sells a put near the money and buys as many bull call spreads as its
// premium pays for.
func (m menu) sigo() (Position, bool) {
	sold, ok1 := m.find(Sell, pricing.Put, 0.50, 0, math.Inf(1))
	// The calls are above the put, as in 165, then 167 and 169.
	bought, ok2 := m.find(Buy, pricing.Call, 0.40, math.Max(m.spot, sold.Strike), math.Inf(1))
	if !ok1 || !ok2 {
		return nil, false
	}
	cap, ok := m.above(pricing.Call, bought.Strike, m.gap())
	spread := bought.Price - cap.Close
	if !ok || spread <= 0 {
		return nil, false
	}
	n := min(int(math.Floor(sold.Price/spread)), maxSigoSpreads)
	if n < 1 {
		return nil, false
	}
	bought.Quantity, sold.Quantity = n, 1
	return Position{sold, bought, legOf(Sell, cap, n)}, true
}

// brokenWing buys a put near the money, sells two lower and buys one below
// them, closer than the first: the position loses at most what it cost.
func (m menu) brokenWing(share float64) (Position, bool) {
	// The put bought nearest to the money whose butterfly costs within the share.
	tops := m.sorted(pricing.Put)
	slices.SortStableFunc(tops, func(a, b market.OptionQuote) int {
		return int(math.Copysign(1, math.Abs(math.Abs(a.Valuation.Delta)-0.5)-math.Abs(math.Abs(b.Valuation.Delta)-0.5)))
	})
	for _, top := range tops {
		if math.Abs(math.Abs(top.Valuation.Delta)-0.5) > deltaTolerance*2 {
			break
		}
		if p, ok := m.wing(top, share); ok {
			return p, true
		}
	}
	return nil, false
}

func (m menu) wing(top market.OptionQuote, share float64) (Position, bool) {
	middle, ok := m.below(pricing.Put, top.Strike, wingGap*m.spot)
	if !ok {
		return nil, false
	}
	width := top.Strike - middle.Strike
	wing, ok := m.below(pricing.Put, middle.Strike, width/2)
	if !ok || middle.Strike-wing.Strike >= width {
		return nil, false
	}
	p := Position{leg(Buy, top), legOf(Sell, middle, 2), legOf(Buy, wing, 1)}
	if cost := p.Cost(); cost <= 0 || cost > share*width {
		return nil, false
	}
	return p, true
}

// equityButterfly sells two calls above the money and buys one higher, for a
// credit larger than the distance between them.
func (m menu) equityButterfly() (Position, bool) {
	sold, ok := m.find(Sell, pricing.Call, 0.40, math.Nextafter(m.spot, 0), math.Inf(1))
	if !ok {
		return nil, false
	}
	cap, ok := m.above(pricing.Call, sold.Strike, m.gap())
	if !ok || 2*sold.Price-cap.Close <= cap.Strike-sold.Strike {
		return nil, false
	}
	return Position{m.stock, legOf(Sell, sold.asQuote(m), 2), legOf(Buy, cap, 1)}, true
}

func (m menu) coveredStrangle() (Position, bool) {
	call, ok1 := m.find(Sell, pricing.Call, 0.30, m.spot, math.Inf(1))
	put, ok2 := m.find(Sell, pricing.Put, 0.30, 0, m.spot)
	return Position{m.stock, call, put}, ok1 && ok2
}

func (m menu) coveredStraddle() (Position, bool) {
	call, ok1 := m.find(Sell, pricing.Call, 0.50, 0, math.Inf(1))
	put, ok2 := m.find(Sell, pricing.Put, 0.50, math.Nextafter(call.Strike, 0), math.Nextafter(call.Strike, math.Inf(1)))
	return Position{m.stock, call, put}, ok1 && ok2
}

// slide is a put slide that pays for itself.
func (m menu) slide(support float64) (Position, bool) {
	p, ok := m.putSlide(support)
	return p, ok && p.Cost() <= 0
}

// putSlide buys the first put in the money, sells the next one down and
// sells a third at or below the support.
func (m menu) putSlide(support float64) (Position, bool) {
	top, ok := m.above(pricing.Put, m.spot, 0)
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
	return Position{leg(Buy, top), leg(Sell, middle), leg(Sell, low)}, true
}

// callSlide mirrors putSlide above the price, with a far call against a
// rally past the third.
func (m menu) callSlide(resistance float64) (Position, bool) {
	bottom, ok := m.below(pricing.Call, m.spot, 0)
	if !ok {
		return nil, false
	}
	middle, ok := m.above(pricing.Call, bottom.Strike, m.gap())
	if !ok {
		return nil, false
	}
	high, ok := m.atLeast(pricing.Call, math.Max(resistance, middle.Strike+m.gap()))
	if !ok {
		return nil, false
	}
	tail, ok := m.find(Buy, pricing.Call, tailDelta, high.Strike, math.Inf(1))
	if !ok {
		return nil, false
	}
	return Position{leg(Buy, bottom), leg(Sell, middle), leg(Sell, high), tail}, true
}

// atLeast returns the lowest option at or above the strike.
func (m menu) atLeast(kind pricing.Kind, strike float64) (market.OptionQuote, bool) {
	return m.above(kind, math.Nextafter(strike, 0), 0)
}

// hexabox needs no credit: each side gains where the other loses, and the
// far call caps a rally.
func (m menu) hexabox(support, resistance float64) (Position, bool) {
	puts, ok1 := m.putSlide(support)
	calls, ok2 := m.callSlide(resistance)
	return append(puts, calls...), ok1 && ok2
}

// levered sells one option and buys ten spreads that start within leveredGap
// of it, with a far call against a rally, for nothing or a credit. Of the
// spreads that qualify it takes the nearest.
func (m menu) levered(sold market.OptionQuote, kind pricing.Kind) (Position, bool) {
	options := m.sorted(kind)
	if kind == pricing.Put {
		slices.Reverse(options)
	}
	for _, b := range options {
		distance := b.Strike - sold.Strike
		if kind == pricing.Put {
			distance = -distance
		}
		if distance <= 0 && !(kind == pricing.Put && distance == 0) {
			continue
		}
		if distance > leveredGap*m.spot+1e-9 {
			break
		}
		cap, ok := m.above(kind, b.Strike, m.gap())
		if kind == pricing.Put {
			cap, ok = m.below(kind, b.Strike, m.gap())
		}
		if !ok || cap.Close >= b.Close {
			continue
		}
		tail, ok := m.find(Buy, pricing.Call, tailDelta, math.Max(sold.Strike, cap.Strike), math.Inf(1))
		if !ok {
			return nil, false
		}
		p := Position{leg(Sell, sold), legOf(Buy, b, leverage), legOf(Sell, cap, leverage), tail}
		if p.Cost() <= 0 {
			return p, true
		}
	}
	return nil, false
}

func (m menu) monster() (Position, bool) {
	sold, ok := m.find(Sell, pricing.Call, 0.45, m.spot, math.Inf(1))
	if !ok {
		return nil, false
	}
	return m.levered(sold.asQuote(m), pricing.Call)
}

func (m menu) fence() (Position, bool) {
	sold, ok := m.find(Sell, pricing.Call, 0.60, 0, m.spot)
	if !ok {
		return nil, false
	}
	return m.levered(sold.asQuote(m), pricing.Put)
}

// asQuote finds the option of a leg again: a call and a put can share the
// strike.
func (l Leg) asQuote(m menu) market.OptionQuote {
	for _, o := range m.options {
		if o.Ticker == l.Ticker && o.Strike == l.Strike && leg(l.Side, o).Instrument == l.Instrument {
			return o
		}
	}
	return market.OptionQuote{}
}

// boosterVertical holds the share, sells two calls near the money and buys
// the lowest call in the money that keeps the cost of the options within the
// share of their distance.
func (m menu) boosterVertical(share float64) (Position, bool) {
	sold, ok := m.find(Sell, pricing.Call, 0.45, m.spot, math.Inf(1))
	if !ok {
		return nil, false
	}
	for _, b := range m.sorted(pricing.Call) {
		if b.Strike >= m.spot {
			break
		}
		if b.Close-2*sold.Price <= share*(sold.Strike-b.Strike) {
			return Position{m.stock, leg(Buy, b), legOf(Sell, sold.asQuote(m), 2)}, true
		}
	}
	return nil, false
}

// boosterReverse sells two puts at the money and buys the highest put above
// them that the two pay for.
func (m menu) boosterReverse() (Position, bool) {
	sold, ok := m.find(Sell, pricing.Put, 0.50, 0, math.Inf(1))
	if !ok {
		return nil, false
	}
	options := m.sorted(pricing.Put)
	for i := len(options) - 1; i >= 0; i-- {
		b := options[i]
		if b.Strike <= sold.Strike {
			break
		}
		if b.Close <= 2*sold.Price {
			return Position{leg(Buy, b), legOf(Sell, sold.asQuote(m), 2)}, true
		}
	}
	return nil, false
}

// putBackspread mirrors the call backspread below the price.
func (m menu) putBackspread() (Position, bool) {
	sold, ok := m.find(Sell, pricing.Put, m.tune.of("sold_delta"), 0, math.Inf(1))
	if !ok {
		return nil, false
	}
	bought, ok := m.find(Buy, pricing.Put, m.tune.of("bought_delta"), 0, sold.Strike)
	bought.Quantity = 2
	return Position{sold, bought}, ok && bought.Price < sold.Price
}

// Deltas of the fence: the put bought near the money, the put and the call
// sold far enough to pay for most of it.
const (
	fenceBought  = 0.40
	fenceSoldPut = 0.15
	fenceCall    = 0.25
)

// classicFence holds the share, buys a put, sells one below it and sells a call.
func (m menu) classicFence() (Position, bool) {
	put, ok1 := m.find(Buy, pricing.Put, m.tune.of("bought_delta"), 0, m.spot)
	floor, ok2 := m.find(Sell, pricing.Put, m.tune.of("sold_put_delta"), 0, put.Strike)
	call, ok3 := m.find(Sell, pricing.Call, m.tune.of("call_delta"), m.spot, math.Inf(1))
	return Position{m.stock, put, floor, call}, ok1 && ok2 && ok3
}
