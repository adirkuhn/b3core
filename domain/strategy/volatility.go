package strategy

import (
	"math"
	"slices"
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

var (
	chartEnter = chart.Enter
	bullish    = chart.Bullish
	bearish    = chart.Bearish
)

func (m menu) shortStrangle() (Position, bool) {
	call, ok1 := m.find(Sell, pricing.Call, m.tune.of("sold_delta"), m.spot, math.Inf(1))
	put, ok2 := m.find(Sell, pricing.Put, m.tune.of("sold_delta"), 0, m.spot)
	return Position{call, put}, ok1 && ok2
}

func (m menu) shortStraddle() (Position, bool) {
	call, ok1 := m.find(Sell, pricing.Call, 0.50, 0, math.Inf(1))
	put, ok2 := m.find(Sell, pricing.Put, 0.50, math.Nextafter(call.Strike, 0), math.Nextafter(call.Strike, math.Inf(1)))
	return Position{call, put}, ok1 && ok2
}

// The move the share usually makes on its results, against the one the
// market prices, chooses what is bought before them.
const (
	// LastResults is how many past results tell the usual move, and
	// fewestResults the fewest that do.
	LastResults   = 8
	fewestResults = 4
	// A usual move this many times the priced one buys the straddle at the
	// money, and one below priceOver of it buys nothing.
	straddleOver = 1.3
	priceOver    = 0.8
)

// MovePriced means that the market prices a bigger move than the share
// usually makes on its results: the options are dear for it.
const MovePriced Reason = "move_priced"

// StraddleFits means that the usual move is well beyond the priced one: the
// straddle at the money is bought instead of a strangle.
const StraddleFits Reason = "straddle_fits"

// TypicalMove is the median of the moves of the share on its last results,
// each from the close before to the close after; false with fewer than four.
func TypicalMove(moves []float64) (float64, bool) {
	if len(moves) < fewestResults {
		return 0, false
	}
	sorted := slices.Sorted(slices.Values(moves))
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2], true
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2, true
}

// pricedMove is what the straddle at the money costs, as a share of the spot:
// the move the market prices to the expiry.
func (m menu) pricedMove() (float64, bool) {
	call, ok1 := m.find(Buy, pricing.Call, 0.50, 0, math.Inf(1))
	put, ok2 := m.find(Buy, pricing.Put, 0.50, math.Nextafter(call.Strike, 0), math.Nextafter(call.Strike, math.Inf(1)))
	if !ok1 || !ok2 || m.spot <= 0 {
		return 0, false
	}
	return (call.Price + put.Price) / m.spot, true
}

// movesOf compares the usual move on the results with the priced one, for a
// structure that buys them; false when either is unknown.
func movesOf(structure Structure, s Situation, m menu) (typical, priced float64, ok bool) {
	if !buysResults(structure) || !resultsAhead(s) || s.ResultsMove == nil {
		return 0, 0, false
	}
	priced, ok = m.pricedMove()
	return *s.ResultsMove, priced, ok
}

// againstMoves tells why the usual move rules out a structure that buys the
// results, if it does.
func againstMoves(structure Structure, s Situation, m menu) (Reason, bool) {
	typical, priced, ok := movesOf(structure, s, m)
	tune := s.Rules.tuning(structure)
	switch {
	case !ok:
	case structure == LongStrangle && tune.of("use_typical_move") == 0:
	case typical < tune.of("priced_over")*priced:
		return MovePriced, true
	case structure == LongStrangle && typical >= tune.of("straddle_over")*priced:
		return StraddleFits, true
	}
	return "", false
}

// longStrangle buys a call above and a put below. Before the results, with
// the usual move known, its break-evens go to that move; a direction the
// chart enters puts the leg on its side at the money.
func (m menu) longStrangle(s Situation) (Position, bool) {
	if s.ResultsMove == nil || !resultsAhead(s) || m.tune.of("use_typical_move") == 0 {
		call, ok1 := m.find(Buy, pricing.Call, m.tune.of("bought_delta"), m.spot, math.Inf(1))
		put, ok2 := m.find(Buy, pricing.Put, m.tune.of("bought_delta"), 0, m.spot)
		return Position{call, put}, ok1 && ok2
	}
	up, down := m.spot*(1+*s.ResultsMove), m.spot*(1-*s.ResultsMove)
	calls, puts := m.sideOf(pricing.Call, func(k float64) bool { return k > m.spot }), m.sideOf(pricing.Put, func(k float64) bool { return k < m.spot })
	var mind func(call, put Leg) float64
	switch d := s.Chart.Decision; {
	case d.Action == chartEnter && d.Direction == bullish:
		atm, ok := m.find(Buy, pricing.Call, 0.50, 0, math.Inf(1))
		if !ok {
			return nil, false
		}
		calls = []Leg{atm}
		mind = func(call, put Leg) float64 { return math.Abs(put.Strike - call.Price - put.Price - down) }
	case d.Action == chartEnter && d.Direction == bearish:
		atm, ok := m.find(Buy, pricing.Put, 0.50, 0, math.Inf(1))
		if !ok {
			return nil, false
		}
		puts = []Leg{atm}
		mind = func(call, put Leg) float64 { return math.Abs(call.Strike + call.Price + put.Price - up) }
	default:
		mind = func(call, put Leg) float64 {
			cost := call.Price + put.Price
			return math.Abs(call.Strike+cost-up) + math.Abs(put.Strike-cost-down)
		}
	}
	var best Position
	bestScore := math.Inf(1)
	for _, call := range calls {
		for _, put := range puts {
			if score := mind(call, put); score < bestScore {
				best, bestScore = Position{call, put}, score
			}
		}
	}
	return best, best != nil
}

// sideOf is every option of a kind bought, whose strike passes.
func (m menu) sideOf(kind pricing.Kind, keep func(strike float64) bool) []Leg {
	var out []Leg
	for _, o := range m.sorted(kind) {
		if keep(o.Strike) && o.Close > 0 {
			out = append(out, leg(Buy, o))
		}
	}
	return out
}
