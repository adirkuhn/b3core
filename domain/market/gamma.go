package market

import (
	"math"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/pricing"
)

// Gamma describes how the open options of an asset may hold or push its
// price. It follows the usual convention that dealers hold the calls the
// market sold and sold the puts the market bought: their gamma is positive
// on calls and negative on puts.
type Gamma struct {
	// CallWall is the strike at or above the price with the most open calls:
	// a ceiling the price tends to respect.
	CallWall float64
	// PutWall is the strike at or below the price with the most open puts: a
	// floor.
	PutWall float64
	// Flip is the price where the net exposure changes sign, nil when it
	// keeps one sign within 20% of the spot.
	Flip *float64
	// MaxPain is the strike at which the holders of the nearest expiry
	// with open contracts receive least.
	MaxPain       float64
	MaxPainExpiry time.Time
	// Net is the net exposure at the spot, in reais of shares that dealers
	// trade for a move of 1%.
	Net float64
	// Containment is true when Net is positive: dealers sell rallies and buy
	// falls, which holds the price. Negative gamma pushes moves further.
	Containment bool
}

// flipRange and flipStep bound the search for the flip around the spot.
const (
	flipRange = 0.20
	flipStep  = 0.0025
)

// GammaOf reads the levels from the options of one session. Options
// without open interest or volatility, or that expire on the day, are left
// out. It reports false when none is left.
func GammaOf(spot float64, date time.Time, selic float64, options []OptionQuote) (Gamma, bool) {
	held := holdings(date, options)
	if len(held) == 0 {
		return Gamma{}, false
	}
	rate := pricing.ContinuousRate(selic)
	// Near the money calls and puts both pile up, and gamma of the options
	// about to expire swamps the rest there: walls are counted in open
	// contracts, each on its own side of the price.
	calls, puts := map[float64]float64{}, map[float64]float64{}
	for _, h := range held {
		if h.option.Kind == pricing.Call {
			calls[h.option.Strike] += float64(*h.option.OpenInterest)
		} else {
			puts[h.option.Strike] += float64(*h.option.OpenInterest)
		}
	}
	g := Gamma{CallWall: largest(calls, func(k float64) bool { return k >= spot }),
		PutWall: largest(puts, func(k float64) bool { return k <= spot }), Net: netAt(held, spot, rate)}
	g.Containment = g.Net > 0
	g.Flip = flip(held, spot, rate)
	g.MaxPain, g.MaxPainExpiry = maxPain(held)
	return g, true
}

// NetGammaAt is the net exposure if the asset were at a price.
func NetGammaAt(price float64, date time.Time, selic float64, options []OptionQuote) float64 {
	return netAt(holdings(date, options), price, pricing.ContinuousRate(selic))
}

type holding struct {
	option OptionQuote
	years  float64
}

func holdings(date time.Time, options []OptionQuote) []holding {
	years := yearsUntil(date)
	var held []holding
	for _, o := range options {
		if o.OpenInterest == nil || *o.OpenInterest <= 0 || o.Valuation == nil || o.Valuation.Volatility <= 0 {
			continue
		}
		if y := years(o.Expiry); y > 0 {
			held = append(held, holding{o, y})
		}
	}
	return held
}

// exposure is positive for calls and negative for puts.
func (h holding) exposure(price, rate float64) float64 {
	o := h.option
	gamma := pricing.Option{Kind: o.Kind, Spot: price, Strike: o.Strike, Years: h.years, Rate: rate}.Greeks(o.Valuation.Volatility).Gamma
	e := float64(*o.OpenInterest) * gamma * price * price * 0.01
	if o.Kind == pricing.Put {
		return -e
	}
	return e
}

func netAt(held []holding, price, rate float64) float64 {
	net := 0.0
	for _, h := range held {
		net += h.exposure(price, rate)
	}
	return net
}

// largest returns the strike with most contracts on its side, or on any
// side when that one has none. The lower strike wins a tie.
func largest(by map[float64]float64, side func(float64) bool) float64 {
	strikes := make([]float64, 0, len(by))
	for k := range by {
		strikes = append(strikes, k)
	}
	slices.Sort(strikes)
	pick := func(ok func(float64) bool) (float64, bool) {
		best, top := 0.0, 0.0
		for _, k := range strikes {
			if ok(k) && by[k] > top {
				best, top = k, by[k]
			}
		}
		return best, top > 0
	}
	if k, ok := pick(side); ok {
		return k
	}
	k, _ := pick(func(float64) bool { return true })
	return k
}

// flip finds the change of sign nearest to the spot, between two steps.
func flip(held []holding, spot, rate float64) *float64 {
	at := func(p float64) float64 { return netAt(held, p, rate) }
	here := at(spot)
	steps := int(flipRange / flipStep)
	for i := 1; i <= steps; i++ {
		for _, dir := range []float64{-1, 1} {
			inner := spot * (1 + dir*flipStep*float64(i-1))
			outer := spot * (1 + dir*flipStep*float64(i))
			a, b := at(inner), at(outer)
			if i == 1 {
				a = here
			}
			if math.Signbit(a) != math.Signbit(b) {
				// Linear between the two steps.
				p := inner + (outer-inner)*a/(a-b)
				return &p
			}
		}
	}
	return nil
}

// maxPain looks at the nearest expiry with open contracts.
func maxPain(held []holding) (float64, time.Time) {
	nearest := held[0].option.Expiry
	for _, h := range held {
		if h.option.Expiry.Before(nearest) {
			nearest = h.option.Expiry
		}
	}
	var strikes []float64
	for _, h := range held {
		if h.option.Expiry.Equal(nearest) && !slices.Contains(strikes, h.option.Strike) {
			strikes = append(strikes, h.option.Strike)
		}
	}
	slices.Sort(strikes)
	best, least := strikes[0], math.Inf(1)
	for _, k := range strikes {
		paid := 0.0
		for _, h := range held {
			o := h.option
			if !o.Expiry.Equal(nearest) {
				continue
			}
			if o.Kind == pricing.Call {
				paid += float64(*o.OpenInterest) * math.Max(0, k-o.Strike)
			} else {
				paid += float64(*o.OpenInterest) * math.Max(0, o.Strike-k)
			}
		}
		if paid < least {
			best, least = k, paid
		}
	}
	return best, nearest
}
