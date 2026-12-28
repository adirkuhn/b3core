package realtime

import (
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// Valued is an option priced by the quotes of Profit during the session.
type Valued struct {
	// Mid is the middle of the bid and ask, or the last of today when a
	// side is missing.
	Mid        float64
	Volatility float64
	Greeks     pricing.Greeks
}

// Value computes the volatility that explains the mid of a fresh quote at
// the live spot, and the Greeks at it, from the session of now to the
// expiry. It is false for a stale quote, for one with no price of today, and
// for a price no volatility explains.
func Value(option market.OptionQuote, quote Quote, spot, selic float64, now time.Time) (Valued, bool) {
	if !quote.Fresh(now) || spot <= 0 {
		return Valued{}, false
	}
	mid, ok := midOf(quote, now)
	if !ok {
		return Valued{}, false
	}
	years := float64(calendar.SessionsBetween(calendar.Today(now), option.Expiry)) / pricing.SessionsPerYear
	if years <= 0 {
		return Valued{}, false
	}
	model := pricing.Option{Kind: option.Kind, Spot: spot, Strike: option.Strike, Years: years, Rate: pricing.ContinuousRate(selic)}
	sigma, ok := model.ImpliedVolatility(mid)
	if !ok {
		return Valued{}, false
	}
	return Valued{Mid: mid, Volatility: sigma, Greeks: model.Greeks(sigma)}, true
}

func midOf(q Quote, now time.Time) (float64, bool) {
	if q.Bid != nil && q.Ask != nil && *q.Ask >= *q.Bid {
		return (*q.Bid + *q.Ask) / 2, true
	}
	if q.Last != nil && q.TradedAt != nil && calendar.Today(*q.TradedAt).Equal(calendar.Today(now)) {
		return *q.Last, true
	}
	return 0, false
}
