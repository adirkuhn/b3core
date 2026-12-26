// Package strategy suggests option structures and measures their risk.
package strategy

import (
	"math"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/pricing"
)

// Side tells whether a leg is bought or sold.
type Side string

// The sides.
const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

// Instrument is what a leg consists of.
type Instrument string

// The instruments.
const (
	Stock Instrument = "stock"
	Call  Instrument = "call"
	Put   Instrument = "put"
)

// Leg is a share or an option bought or sold in a number of units.
type Leg struct {
	Side       Side
	Instrument Instrument
	Ticker     string
	// Strike is zero for a share.
	Strike float64
	Price  float64
	// Quantity is one in suggestions, which are priced per unit, except for
	// ratios such as the two calls bought in a call backspread.
	Quantity int
	// Later is set on an option that expires after the position's expiry.
	Later *Later
}

// Later describes an option that outlives the expiry of its position: at
// that expiry it is still worth its price in the pricing model.
type Later struct {
	Expiry time.Time
	// Years is the time it still has at the expiry of the position.
	Years      float64
	Volatility float64
	// Rate is continuously compounded.
	Rate float64
}

// sign is the units held: negative when sold.
func (l Leg) sign() float64 {
	if l.Side == Sell {
		return -float64(l.Quantity)
	}
	return float64(l.Quantity)
}

// valueAt returns what one bought unit is worth at expiry.
func (l Leg) valueAt(spot float64) float64 {
	if l.Later != nil && l.Instrument != Stock && spot > 0 {
		kind := pricing.Call
		if l.Instrument == Put {
			kind = pricing.Put
		}
		return pricing.Option{Kind: kind, Spot: spot, Strike: l.Strike, Years: l.Later.Years, Rate: l.Later.Rate}.Price(l.Later.Volatility)
	}
	switch l.Instrument {
	case Call:
		return math.Max(spot-l.Strike, 0)
	case Put:
		return math.Max(l.Strike-spot, 0)
	default:
		return spot
	}
}

// Position is a set of legs measured at one expiry. Legs that expire later
// carry Later.
type Position []Leg

// curved tells a position whose result is no longer straight between its
// strikes, because some legs still have time value.
func (p Position) curved() bool {
	for _, l := range p {
		if l.Later != nil {
			return true
		}
	}
	return false
}

// gridSteps is how finely a curved position is sampled.
const gridSteps = 800

// samples are the prices at which a position is measured: its corners and,
// when curved, a fine grid up to three times its highest strike.
func (p Position) samples() []float64 {
	corners := p.corners()
	if !p.curved() {
		return corners
	}
	top := 3 * corners[len(corners)-1]
	out := slices.Clone(corners)
	for i := 1; i <= gridSteps; i++ {
		out = append(out, top*float64(i)/gridSteps)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Cost is the net price of the position. It is negative when money is received.
func (p Position) Cost() float64 {
	var cost float64
	for _, l := range p {
		cost += l.sign() * l.Price
	}
	return cost
}

// ProfitAt returns the profit at expiry for a price of the share.
func (p Position) ProfitAt(spot float64) float64 {
	profit := -p.Cost()
	for _, l := range p {
		profit += l.sign() * l.valueAt(spot)
	}
	return profit
}

// slopeAbove is how much the profit grows per unit above the last strike.
func (p Position) slopeAbove() float64 {
	var slope float64
	for _, l := range p {
		if l.Instrument != Put {
			slope += l.sign()
		}
	}
	return slope
}

// corners are the prices between which the profit is a straight line.
func (p Position) corners() []float64 {
	corners := []float64{0}
	for _, l := range p {
		if l.Instrument != Stock {
			corners = append(corners, l.Strike)
		}
	}
	slices.Sort(corners)
	return slices.Compact(corners)
}

// MaxProfit returns false when the profit has no limit.
func (p Position) MaxProfit() (float64, bool) {
	best := math.Inf(-1)
	for _, corner := range p.samples() {
		best = math.Max(best, p.ProfitAt(corner))
	}
	return best, p.slopeAbove() <= 0
}

// MaxLoss returns the loss as a positive number, or false when it has no limit.
func (p Position) MaxLoss() (float64, bool) {
	worst := math.Inf(1)
	for _, corner := range p.samples() {
		worst = math.Min(worst, p.ProfitAt(corner))
	}
	// A position that gains at every price loses nothing.
	return math.Max(-worst, 0), p.slopeAbove() >= 0
}

// Breakevens returns the prices at which the result changes sign.
func (p Position) Breakevens() []float64 {
	if p.curved() {
		return p.curvedBreakevens()
	}
	var found []float64
	corners := p.corners()
	for i, low := range corners {
		from := p.ProfitAt(low)
		slope := p.slopeAbove()
		high := math.Inf(1)
		if i+1 < len(corners) {
			high = corners[i+1]
			slope = (p.ProfitAt(high) - from) / (high - low)
		}
		if slope == 0 {
			continue
		}
		if at := low - from/slope; at > low && at <= high {
			found = append(found, at)
		}
	}
	return found
}

// CurvePoint is the result of a position at a price of the share.
type CurvePoint struct {
	Price  float64
	Profit float64
}

// curvePoints is how many points describe a curved position.
const curvePoints = 161

// Curve describes the result of a position with later legs, from a quarter
// of its lowest strike to twice its highest, through every strike, where
// the result turns. It is nil for a position whose result is straight
// between strikes, which its legs describe.
func (p Position) Curve() []CurvePoint {
	if !p.curved() {
		return nil
	}
	corners := p.corners()
	low, high := corners[min(1, len(corners)-1)]/4, 2*corners[len(corners)-1]
	prices := slices.DeleteFunc(slices.Clone(corners), func(c float64) bool { return c < low })
	for i := range curvePoints {
		prices = append(prices, low+(high-low)*float64(i)/(curvePoints-1))
	}
	slices.Sort(prices)
	prices = slices.Compact(prices)
	out := make([]CurvePoint, len(prices))
	for i, price := range prices {
		out[i] = CurvePoint{Price: price, Profit: p.ProfitAt(price)}
	}
	return out
}

// curvedBreakevens finds the changes of sign between samples, by bisection.
func (p Position) curvedBreakevens() []float64 {
	var found []float64
	samples := p.samples()
	for i := 1; i < len(samples); i++ {
		low, high := samples[i-1], samples[i]
		a, b := p.ProfitAt(low), p.ProfitAt(high)
		if a == 0 || math.Signbit(a) == math.Signbit(b) {
			continue
		}
		for range 60 {
			middle := (low + high) / 2
			if math.Signbit(p.ProfitAt(middle)) == math.Signbit(a) {
				low = middle
			} else {
				high = middle
			}
		}
		found = append(found, (low+high)/2)
	}
	return found
}

// ProbabilityOfProfit returns the chance of any profit at expiry.
func (p Position) ProbabilityOfProfit(prices pricing.Distribution) float64 {
	var probability float64
	low, above := 0.0, 1.0
	for _, high := range append(p.Breakevens(), math.Inf(1)) {
		next := 0.0
		middle := low + 1 // any price above the last break-even
		if !math.IsInf(high, 1) {
			next = prices.ProbabilityAbove(high)
			middle = (low + high) / 2
		}
		if p.ProfitAt(middle) > 0 {
			probability += above - next
		}
		low, above = high, next
	}
	return probability
}

// Greeks returns the sensitivities of the whole position from those of each
// option by ticker. A share has a delta of one. It returns false when an
// option has no valuation.
func (p Position) Greeks(valuations map[string]pricing.Greeks) (pricing.Greeks, bool) {
	var total pricing.Greeks
	for _, l := range p {
		g := pricing.Greeks{Delta: 1}
		if l.Instrument != Stock {
			var ok bool
			if g, ok = valuations[l.Ticker]; !ok {
				return pricing.Greeks{}, false
			}
		}
		units := l.sign()
		total.Delta += units * g.Delta
		total.Gamma += units * g.Gamma
		total.Theta += units * g.Theta
		total.Vega += units * g.Vega
	}
	return total, true
}

// Structure is the name of a kind of position.
type Structure string

// The structures.
const (
	BullCallSpread Structure = "bull_call_spread"
	BullPutSpread  Structure = "bull_put_spread"
	BearPutSpread  Structure = "bear_put_spread"
	BearCallSpread Structure = "bear_call_spread"
	IronCondor     Structure = "iron_condor"
	CoveredCall    Structure = "covered_call"
	Collar         Structure = "collar"
	LongStraddle   Structure = "long_straddle"
	// RateTrade buys the share and sells a call in the money, to earn a rate
	// to the expiry ("operação de taxa").
	RateTrade Structure = "rate_trade"
	// CallBackspread, the Boi, sells one call near the money and buys two
	// above. It gains without limit on a strong rise.
	CallBackspread Structure = "call_backspread"
	// Custom is a position built by hand.
	Custom Structure = "custom"
)

// Levels are prices of the share that matter for managing a position.
type Levels struct {
	Entry       float64
	StopLower   *float64
	StopUpper   *float64
	TargetLower *float64
	TargetUpper *float64
}

// Idea is a position that fits the situation of an asset.
type Idea struct {
	Structure Structure
	Expiry    time.Time
	Legs      Position
	Levels    Levels
	// ProbChart and ProbTheoretical are independent of each other.
	ProbChart       float64
	ProbTheoretical float64
	// Plan is nil for strategies built by hand and suggestions made before plans.
	Plan *Plan
	// Returns is nil when the profit has no limit.
	Returns *Returns
}

// StressLoss is the worst loss at the expiry for any price within a shock of
// the spot, down or up: an estimate of the margin, not the one of B3.
func (p Position) StressLoss(spot, shock float64) float64 {
	low, high := spot*(1-shock), spot*(1+shock)
	prices := []float64{low, high, spot}
	for _, l := range p {
		if l.Strike > low && l.Strike < high {
			prices = append(prices, l.Strike)
		}
	}
	worst := 0.0
	for _, price := range prices {
		worst = math.Min(worst, p.ProfitAt(price))
	}
	return -worst
}
