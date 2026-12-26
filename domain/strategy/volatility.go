package strategy

import (
	"math"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// The structures that sell or buy the volatility alone, without the share.
const (
	// ShortStrangle sells a call above the price and a put below. It earns
	// while the price stays between them and loses without a limit outside.
	ShortStrangle Structure = "short_strangle"
	// ShortStraddle sells a call and a put at the money, at one strike.
	ShortStraddle Structure = "short_straddle"
	// LongStrangle buys a call above the price and a put below, for a strong
	// move to either side, as the results of the company may bring.
	LongStrangle Structure = "long_strangle"
)

const (
	// soldDelta is the delta of each option of a short strangle.
	soldDelta = 0.20
	// boughtDelta is the delta of each option of a long strangle.
	boughtDelta = 0.25
	// resultsWeek is how many sessions before the results they are bought.
	resultsWeek = week
)

// ResultsBeforeExpiry means that the results of the company come out before
// the expiry of a structure that sells the volatility alone.
const ResultsBeforeExpiry Reason = "results_before_expiry"

// ExpiryBeforeResults means that a structure that buys the move of the
// results would expire before them.
const ExpiryBeforeResults Reason = "expiry_before_results"

// SellsAlone tells the structures that sell a call alone: their loss has no
// limit, so they earn on the margin they tie up, and they stay clear of the
// results.
func SellsAlone(structure Structure) bool {
	return structure == ShortStrangle || structure == ShortStraddle
}

// buysResults tells the structures that buy the move of the results.
func buysResults(structure Structure) bool {
	return structure == LongStrangle || structure == LongStraddle
}

// resultsAhead tells whether the results of the company, as estimated, come
// out within a week of sessions.
func resultsAhead(s Situation) bool {
	return s.Release != nil && !s.Release.Before(s.Date) && !s.Release.After(calendar.SessionsAfter(s.Date, resultsWeek))
}

// volatilityStructures sells the volatility alone in a range while it is
// rich, and buys it before the results while it is not.
func volatilityStructures(s Situation, bracket Bracket) []Structure {
	var out []Structure
	if bracket == High && s.Chart.Regime == chart.Range {
		out = append(out, ShortStrangle, ShortStraddle)
	}
	if (bracket == Low || bracket == Middle) && resultsAhead(s) {
		out = append(out, LongStraddle, LongStrangle)
	}
	return out
}

// againstResults tells why an expiry does not fit a structure and the
// results of the company, if it does not.
func againstResults(structure Structure, s Situation, expiry time.Time) (Reason, bool) {
	switch {
	case s.Release == nil:
	case SellsAlone(structure) && !s.Release.After(expiry):
		return ResultsBeforeExpiry, true
	case buysResults(structure) && resultsAhead(s) && !expiry.After(*s.Release):
		return ExpiryBeforeResults, true
	}
	return "", false
}

func (m menu) shortStrangle() (Position, bool) {
	call, ok1 := m.find(Sell, pricing.Call, soldDelta, m.spot, math.Inf(1))
	put, ok2 := m.find(Sell, pricing.Put, soldDelta, 0, m.spot)
	return Position{call, put}, ok1 && ok2
}

func (m menu) shortStraddle() (Position, bool) {
	call, ok1 := m.find(Sell, pricing.Call, 0.50, 0, math.Inf(1))
	put, ok2 := m.find(Sell, pricing.Put, 0.50, math.Nextafter(call.Strike, 0), math.Nextafter(call.Strike, math.Inf(1)))
	return Position{call, put}, ok1 && ok2
}

func (m menu) longStrangle() (Position, bool) {
	call, ok1 := m.find(Buy, pricing.Call, boughtDelta, m.spot, math.Inf(1))
	put, ok2 := m.find(Buy, pricing.Put, boughtDelta, 0, m.spot)
	return Position{call, put}, ok1 && ok2
}
