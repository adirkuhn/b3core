package strategy

import (
	"math"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// StressFalls are the falls of the share at which a far put is measured.
var StressFalls = []float64{0.1, 0.2, 0.3}

// Stress is the result of a far put at its expiry after a fall of the share.
type Stress struct {
	Fall   float64
	Profit float64
}

// FarPut is a put sold far out of the money, of a small delta: it keeps its
// premium unless the share falls below the strike, and if assigned buys the
// share at the strike.
type FarPut struct {
	Option   market.OptionQuote
	Sessions int
	// Delta is the size of the put's delta, between 0 and 1.
	Delta float64
	// Volatility is implied by the close of the put.
	Volatility float64
	// Exercise is the chance that the share ends below the strike, in the
	// log-normal model.
	Exercise float64
	// Distance is how far the strike is below the spot, as a share of it.
	Distance float64
	// Breakeven is the strike less the premium.
	Breakeven float64
	// Returns are on the strike less the premium: the capital that buying the
	// share at the strike ties up.
	Returns  Returns
	BelowCDI bool
	Stress   []Stress
}

// FarPuts lists every put out of the money, of every expiry after the day,
// whose delta implied by its close lies between the two given.
func FarPuts(spot float64, day time.Time, options []market.OptionQuote, selic, least, most float64, fees Fees) []FarPut {
	rate := pricing.ContinuousRate(selic)
	var out []FarPut
	for _, o := range options {
		if o.Kind != pricing.Put || !o.Expiry.After(day) || o.Strike >= spot || o.Close <= 0 {
			continue
		}
		sessions := calendar.SessionsBetween(day, o.Expiry)
		years := float64(sessions) / pricing.SessionsPerYear
		model := pricing.Option{Kind: pricing.Put, Spot: spot, Strike: o.Strike, Years: years, Rate: rate}
		sigma, ok := model.ImpliedVolatility(o.Close)
		if !ok {
			continue
		}
		delta := math.Abs(model.Greeks(sigma).Delta)
		if delta < least || delta > most {
			continue
		}
		returns, ok := ReturnsOf(Position{leg(Sell, o)}, sessions, selic, fees.For(Custom))
		if !ok {
			continue
		}
		stress := make([]Stress, len(StressFalls))
		for i, fall := range StressFalls {
			stress[i] = Stress{Fall: fall, Profit: o.Close - math.Max(0, o.Strike-spot*(1-fall))}
		}
		prices := pricing.Distribution{Spot: spot, Years: years, Rate: rate, Volatility: sigma}
		out = append(out, FarPut{Option: o, Sessions: sessions, Delta: delta, Volatility: sigma,
			Exercise: 1 - prices.ProbabilityAbove(o.Strike), Distance: (spot - o.Strike) / spot,
			Breakeven: o.Strike - o.Close, Returns: returns, BelowCDI: returns.Max < returns.CDIPeriod, Stress: stress})
	}
	return out
}
