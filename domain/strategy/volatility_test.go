package strategy_test

import (
	"math"
	"slices"
	"testing"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// deltaOf is the delta of a leg on the expiry of its idea in the fixture.
func deltaOf(t *testing.T, s strategy.Situation, idea strategy.Idea, l strategy.Leg) float64 {
	t.Helper()
	o := quoteOf(t, s, l, idea.Expiry)
	return math.Abs(o.Valuation.Greeks.Delta)
}

// TestNakedStranglesAndStraddlesSellRichVolatilityInARange: a call and a put
// sold alone earn while the price stays, and lose without a limit outside
// their break-evens, which are their stops.
func TestNakedStranglesAndStraddlesSellRichVolatilityInARange(t *testing.T) {
	s := situation(chart.Range, rich)
	// What the price usually travels to the expiry.
	move := s.Spot * s.Volatility * math.Sqrt(24.0/252)
	ideas := strategy.Suggest(s)
	strangle := find(t, ideas, strategy.ShortStrangle)
	call, put := strangle.Legs[0], strangle.Legs[1]
	if len(strangle.Legs) != 2 || call.Side != sell || call.Instrument != strategy.Call || put.Side != sell || put.Instrument != strategy.Put ||
		call.Strike <= s.Spot || put.Strike >= s.Spot {
		t.Fatalf("strangle legs %+v", strangle.Legs)
	}
	for _, l := range strangle.Legs {
		if d := deltaOf(t, s, strangle, l); math.Abs(d-0.20) > 0.08 {
			t.Errorf("strangle %s delta %v, want about 0.20", l.Instrument, d)
		}
	}
	straddle := find(t, ideas, strategy.ShortStraddle)
	if len(straddle.Legs) != 2 || straddle.Legs[0].Strike != straddle.Legs[1].Strike || straddle.Legs[0].Side != sell || straddle.Legs[1].Side != sell {
		t.Fatalf("straddle legs %+v", straddle.Legs)
	}
	for _, idea := range []strategy.Idea{strangle, straddle} {
		if _, bounded := idea.Legs.MaxLoss(); bounded {
			t.Errorf("%s: a call sold alone loses without a limit", idea.Structure)
		}
		b := idea.Legs.Breakevens()
		if l := idea.Levels; len(b) != 2 || l.StopLower == nil || l.StopUpper == nil || *l.StopLower != b[0] || *l.StopUpper != b[1] {
			t.Errorf("%s: levels %+v, want the break-evens %v as stops", idea.Structure, l, b)
		}
		if !idea.Plan.ExitBy.Before(calendar.SessionsBefore(idea.Expiry, 1)) || idea.Plan.Margin == nil || *idea.Plan.Margin <= 0 {
			t.Errorf("%s: plan %+v", idea.Structure, idea.Plan)
		}
		if strategy.AimOf(idea.Legs, s.Spot, move) != strategy.AimSideways {
			t.Errorf("%s: aim %s", idea.Structure, strategy.AimOf(idea.Legs, s.Spot, move))
		}
		if r := idea.Returns; r == nil || r.Capital != *idea.Plan.Margin || r.Max <= 0 {
			t.Errorf("%s: returns %+v, want them on the margin %v", idea.Structure, r, *idea.Plan.Margin)
		}
	}
	for _, other := range []strategy.Situation{situation(chart.Uptrend, rich), situation(chart.Range, fair), situation(chart.Range, cheap)} {
		if got := structures(strategy.Suggest(other)); slices.Contains(got, strategy.ShortStrangle) || slices.Contains(got, strategy.ShortStraddle) {
			t.Errorf("%s at %v: %v", other.Chart.Regime, other.Rank.Value, got)
		}
	}
}

// TestNakedSalesStayClearOfTheResults: the results of the company move the
// price, so no expiry after them is sold.
func TestNakedSalesStayClearOfTheResults(t *testing.T) {
	s := situation(chart.Range, rich)
	s.Release = new(calendar.Date(2027, 1, 20))
	ideas, rejected := strategy.Consider(s)
	// Only the first expiry, on the 15th, comes before the results.
	for _, structure := range []strategy.Structure{strategy.ShortStrangle, strategy.ShortStraddle} {
		idea := find(t, ideas, structure)
		if !idea.Expiry.Equal(calendar.Date(2027, 1, 15)) {
			t.Errorf("%s expires on %s, after the results", structure, idea.Expiry)
		}
	}
	s.Release = new(calendar.Date(2027, 1, 8))
	ideas, rejected = strategy.Consider(s)
	for _, structure := range []strategy.Structure{strategy.ShortStrangle, strategy.ShortStraddle} {
		if slices.Contains(structures(ideas), structure) {
			t.Errorf("%s sold across the results", structure)
		}
		if !slices.Contains(rejected, strategy.Rejection{Structure: structure, Reason: strategy.ResultsBeforeExpiry}) {
			t.Errorf("%s: rejected %v", structure, rejected)
		}
	}
}

// TestLongStranglesAndStraddlesBuyTheMoveOfTheResults: in the week before the
// results, the volatility they bring is bought on an expiry after them.
func TestLongStranglesAndStraddlesBuyTheMoveOfTheResults(t *testing.T) {
	s := situation(chart.Uptrend, fair)
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.LongStrangle) || slices.Contains(got, strategy.LongStraddle) {
		t.Errorf("bought without results ahead: %v", got)
	}
	s.Release = new(calendar.SessionsAfter(friday, 3))
	ideas := strategy.Suggest(s)
	strangle := find(t, ideas, strategy.LongStrangle)
	call, put := strangle.Legs[0], strangle.Legs[1]
	if len(strangle.Legs) != 2 || call.Side != buy || call.Instrument != strategy.Call || put.Side != buy || put.Instrument != strategy.Put ||
		call.Strike <= s.Spot || put.Strike >= s.Spot {
		t.Fatalf("strangle legs %+v", strangle.Legs)
	}
	straddle := find(t, ideas, strategy.LongStraddle)
	for _, idea := range []strategy.Idea{strangle, straddle} {
		if !idea.Expiry.After(*s.Release) {
			t.Errorf("%s expires on %s, before the results", idea.Structure, idea.Expiry)
		}
		if b := idea.Legs.Breakevens(); len(b) != 2 || idea.Levels.TargetLower == nil || *idea.Levels.TargetLower != b[0] {
			t.Errorf("%s: levels %+v", idea.Structure, idea.Levels)
		}
		if strategy.AimOf(idea.Legs, s.Spot, 2) != strategy.AimMove {
			t.Errorf("%s: aim %s", idea.Structure, strategy.AimOf(idea.Legs, s.Spot, 2))
		}
	}
	far := situation(chart.Uptrend, fair)
	far.Release = new(calendar.SessionsAfter(friday, 10))
	dear := situation(chart.Uptrend, rich)
	dear.Release = s.Release
	for name, other := range map[string]strategy.Situation{"results two weeks away": far, "volatility already rich": dear} {
		if got := structures(strategy.Suggest(other)); slices.Contains(got, strategy.LongStrangle) {
			t.Errorf("%s: %v", name, got)
		}
	}
}
