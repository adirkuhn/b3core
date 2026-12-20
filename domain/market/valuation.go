package market

import (
	"math"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// The expiries that describe the volatility of an asset, in sessions.
const (
	nearestExpiry  = 5
	typicalExpiry  = 21
	farthestExpiry = 63
)

// Value links the options to their assets and computes the volatility and
// Greeks of each option, and the volatility at the money of each asset. It
// drops options whose asset was not traded, because they have no spot price.
func (d *Day) Value(selic float64) {
	byISIN := make(map[string]*AssetBar, len(d.Assets))
	for i := range d.Assets {
		byISIN[d.Assets[i].ISIN] = &d.Assets[i]
	}
	years := yearsUntil(d.Date)
	rate := pricing.ContinuousRate(selic)
	kept := d.Options[:0]
	chains := map[*AssetBar][]OptionQuote{}
	for _, o := range d.Options {
		asset, ok := byISIN[o.UnderlyingISIN]
		if !ok {
			continue
		}
		o.Underlying, o.Spot = asset.Ticker, asset.Close
		m := model(o, years(o.Expiry), rate)
		if sigma, ok := m.ImpliedVolatility(o.Close); ok {
			o.Valuation = &Valuation{Volatility: sigma, Greeks: m.Greeks(sigma)}
		}
		kept = append(kept, o)
		chains[asset] = append(chains[asset], o)
	}
	d.Options = kept
	for asset, chain := range chains {
		asset.Volatility = atTheMoney(chain, years)
	}
}

// NewValuation computes the Greeks of an option from its volatility and the
// yearly Selic rate of its date, as Value does. Stored options keep only the
// volatility, because the Greeks follow from it.
func NewValuation(o OptionQuote, volatility, selic float64) Valuation {
	years := float64(calendar.SessionsBetween(o.Date, o.Expiry)) / pricing.SessionsPerYear
	return Valuation{Volatility: volatility, Greeks: model(o, years, pricing.ContinuousRate(selic)).Greeks(volatility)}
}

// model is the pricing model of an option.
func model(o OptionQuote, years, rate float64) pricing.Option {
	return pricing.Option{Kind: o.Kind, Spot: o.Spot, Strike: o.Strike, Years: years, Rate: rate}
}

// yearsUntil returns a function that remembers the few expiries of a day.
func yearsUntil(from time.Time) func(time.Time) float64 {
	known := map[time.Time]float64{}
	return func(expiry time.Time) float64 {
		years, ok := known[expiry]
		if !ok {
			years = float64(calendar.SessionsBetween(from, expiry)) / pricing.SessionsPerYear
			known[expiry] = years
		}
		return years
	}
}

// atTheMoney averages the call and the put closest to the spot price in the
// expiry closest to one month.
func atTheMoney(chain []OptionQuote, years func(time.Time) float64) *float64 {
	sessions := func(o OptionQuote) float64 { return math.Round(years(o.Expiry) * pricing.SessionsPerYear) }
	best := map[pricing.Kind]OptionQuote{}
	var expiry time.Time
	distance := math.Inf(1)
	for _, o := range chain {
		n := sessions(o)
		if o.Valuation == nil || n < nearestExpiry || n > farthestExpiry {
			continue
		}
		if d := math.Abs(n - typicalExpiry); d < distance || d == distance && o.Expiry.Before(expiry) {
			distance, expiry = d, o.Expiry
		}
	}
	for _, o := range chain {
		if o.Valuation == nil || !o.Expiry.Equal(expiry) {
			continue
		}
		if b, ok := best[o.Kind]; !ok || math.Abs(o.Strike-o.Spot) < math.Abs(b.Strike-b.Spot) {
			best[o.Kind] = o
		}
	}
	if len(best) == 0 {
		return nil
	}
	var sum float64
	for _, o := range best {
		sum += o.Valuation.Volatility
	}
	return new(sum / float64(len(best)))
}
