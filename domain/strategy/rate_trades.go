package strategy

import (
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// RateCandidate is one rate trade: buy the share and sell a call in the money,
// which pays the strike at the expiry, or before it when the call is
// exercised early.
type RateCandidate struct {
	Option   market.OptionQuote
	Sessions int
	// Cost is the spot less the premium; Profit is the strike less the cost.
	Cost, Profit float64
	// Protection is how far the share may fall before the trade loses, as a
	// share of the spot.
	Protection float64
	// Extrinsic is the premium beyond the value of the call if exercised now.
	Extrinsic float64
	Returns   Returns
	// BelowCDI is a trade that earns less than the CDI over its sessions.
	BelowCDI bool
}

// RateTrades lists every call in the money whose premium pays more than its
// intrinsic value, of every expiry after the day. Nothing is left out for
// its yield; the caller filters.
func RateTrades(spot float64, day time.Time, options []market.OptionQuote, selic float64, fees Fees) []RateCandidate {
	stock := Leg{Side: Buy, Instrument: Stock, Price: spot, Quantity: 1}
	var out []RateCandidate
	for _, o := range options {
		if o.Kind != pricing.Call || !o.Expiry.After(day) || o.Strike >= spot || o.Close <= 0 || o.Close >= spot {
			continue
		}
		sessions := calendar.SessionsBetween(day, o.Expiry)
		legs := Position{stock, leg(Sell, o)}
		returns, ok := ReturnsOf(legs, sessions, selic, fees.For(RateTrade))
		if !ok {
			continue
		}
		cost := spot - o.Close
		out = append(out, RateCandidate{Option: o, Sessions: sessions, Cost: cost, Profit: o.Strike - cost,
			Protection: (spot - cost) / spot, Extrinsic: o.Close - (spot - o.Strike), Returns: returns,
			BelowCDI: returns.Max < returns.CDIPeriod})
	}
	return out
}
