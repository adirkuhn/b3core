package strategy

import (
	"math"

	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/pricing"
)

const (
	// ShortPut sells a put of delta 0.16 about 45 days away on a good
	// company: assigned, it buys a share it wants below today's price.
	ShortPut Structure = "short_put"
	// ProtectedShortCall sells a call of delta 0.16 about 45 days away on a
	// bad company, with a call further out bought so that the loss has a
	// limit.
	ProtectedShortCall Structure = "protected_short_call"
)

// Quality is how the screener rates the company: the criteria passed, out of
// those that apply.
type Quality struct {
	Score, Applicable int
}

// minApplicable is how many criteria must apply for a rating to count.
const minApplicable = 4

// Good passes two thirds of its criteria or more.
func (q *Quality) Good() bool {
	return q != nil && q.Applicable >= minApplicable && 3*q.Score >= 2*q.Applicable
}

// Bad passes a third of its criteria or fewer.
func (q *Quality) Bad() bool {
	return q != nil && q.Applicable >= minApplicable && 3*q.Score <= q.Applicable
}

// The options sold are about 45 days away (21 to 42 sessions, 31 at best),
// with a delta of 0.16, and left 21 days before the expiry or once the
// price to buy them back is 35% of the credit, 65% of it earned.
const (
	premiumNearest  = 21
	premiumTypical  = 31
	premiumFarthest = 42
	premiumDelta    = 0.16
	protectionDelta = 0.05
	premiumExitDays = 21
	premiumBuyBack  = 0.35
)

// premium tells the structures that sell options about 45 days away.
func premium(structure Structure) bool {
	return structure == ShortPut || structure == ProtectedShortCall
}

// premiumStructures sell puts on good companies and calls on bad ones, while
// options are fair or rich and the trend does not go against them.
func premiumStructures(s Situation, bracket Bracket) []Structure {
	if !s.Rules.Premium || bracket != Middle && bracket != High {
		return nil
	}
	regime := s.Chart.Regime
	switch {
	case s.Quality.Good() && regime != chart.Downtrend && regime != chart.BearishReversal:
		return []Structure{ShortPut}
	case s.Quality.Bad() && regime != chart.Uptrend && regime != chart.BullishReversal:
		return []Structure{ProtectedShortCall}
	}
	return nil
}

func (m menu) shortPut() (Position, bool) {
	put, ok := m.find(Sell, pricing.Put, m.tune.of("sold_delta"), 0, m.spot)
	return Position{put}, ok
}

func (m menu) protectedShortCall() (Position, bool) {
	sold, ok := m.find(Sell, pricing.Call, m.tune.of("sold_delta"), m.spot, math.Inf(1))
	if !ok {
		return nil, false
	}
	bought, ok := m.find(Buy, pricing.Call, m.tune.of("protection_delta"), sold.Strike, math.Inf(1))
	return Position{sold, bought}, ok
}

// premiumPlan leaves on the last session at least 21 days before the expiry,
// or when the options sold can be bought back for 35% of the credit.
func premiumPlan(p *Plan, legs Position, expiry time.Time, tune tuning) {
	latest := expiry.AddDate(0, 0, -int(tune.of("exit_days")))
	if !calendar.IsSession(latest) {
		latest = calendar.PreviousSession(latest)
	}
	p.ExitBy = latest
	p.BuyBack = new(tune.of("buy_back") * -legs.Cost())
}
