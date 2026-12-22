package strategy_test

import (
	"math"
	"slices"
	"testing"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// shape is the side, instrument and quantity of each leg, in order.
type shape []struct {
	side       strategy.Side
	instrument strategy.Instrument
	quantity   int // 0 is any number, the same for every such leg
}

func (want shape) matches(legs strategy.Position) bool {
	if len(legs) != len(want) {
		return false
	}
	free := 0
	for i, l := range legs {
		if l.Side != want[i].side || l.Instrument != want[i].instrument {
			return false
		}
		switch q := want[i].quantity; {
		case q > 0 && l.Quantity != q, q == 0 && l.Quantity < 1, q == 0 && free > 0 && l.Quantity != free:
			return false
		case q == 0:
			free = l.Quantity
		}
	}
	return true
}

var (
	buy, sell         = strategy.Buy, strategy.Sell
	stock, call, put  = strategy.Stock, strategy.Call, strategy.Put
	cheap, fair, rich = 0.1, 0.4, 0.9
	usualDay, farMove = 0.8, 5.0 // ATR: a target two usual days away, or a strong move
	anyNumber         = 0
)

func strikes(legs strategy.Position) []float64 {
	out := make([]float64, len(legs))
	for i, l := range legs {
		out[i] = l.Strike
	}
	return out
}

// TestStructures checks the legs of each structure and the rule on its
// money, in the situation that calls for it.
func TestStructures(t *testing.T) {
	for _, tt := range []struct {
		structure strategy.Structure
		regime    chart.Regime
		rank, atr float64
		shape     shape
		// check gets the strikes and the net cost per unit.
		check func(k []float64, cost float64) bool
	}{
		{strategy.Sigo, chart.Uptrend, rich, usualDay,
			shape{{sell, put, 1}, {buy, call, anyNumber}, {sell, call, anyNumber}},
			// The put pays for the call spreads: zero cost or a credit.
			func(k []float64, cost float64) bool {
				return math.Abs(k[0]-40) <= 1 && k[0] < k[1] && k[1] < k[2] && cost <= 0
			}},
		{strategy.BrokenWingPut, chart.Downtrend, cheap, usualDay,
			shape{{buy, put, 1}, {sell, put, 2}, {buy, put, 1}},
			// The lower wing is narrower, so nothing is lost on a crash.
			func(k []float64, cost float64) bool {
				return k[0] > k[1] && k[1] > k[2] && k[1]-k[2] < k[0]-k[1] && cost > 0
			}},
		{strategy.EquityButterfly, chart.Range, rich, usualDay,
			shape{{buy, stock, 1}, {sell, call, 2}, {buy, call, 1}},
			func(k []float64, cost float64) bool { return k[1] >= 40 && k[2] > k[1] }},
		{strategy.CoveredStrangle, chart.Uptrend, rich, usualDay,
			shape{{buy, stock, 1}, {sell, call, 1}, {sell, put, 1}},
			func(k []float64, cost float64) bool { return k[1] > 40 && k[2] < 40 }},
		{strategy.CoveredStraddle, chart.Range, rich, usualDay,
			shape{{buy, stock, 1}, {sell, call, 1}, {sell, put, 1}},
			func(k []float64, cost float64) bool { return k[1] == k[2] && math.Abs(k[1]-40) <= 1 }},
		{strategy.Slide, chart.Uptrend, rich, usualDay,
			shape{{buy, put, 1}, {sell, put, 1}, {sell, put, 1}},
			// Bought in the money, the last one sold at the support, for a credit.
			func(k []float64, cost float64) bool {
				return k[0] > 40 && k[1] < k[0] && k[2] < k[1] && k[2] <= 39 && cost <= 0
			}},
		{strategy.MonsterSlide, chart.Uptrend, cheap, farMove,
			shape{{sell, call, 1}, {buy, call, 10}, {sell, call, 10}, {buy, call, 1}},
			func(k []float64, cost float64) bool {
				return k[0] < k[1] && k[1] < k[2] && k[2] < k[3] && k[1]-k[0] <= 0.05*40+1e-9 && cost <= 0
			}},
		{strategy.LeveragedFence, chart.Downtrend, cheap, farMove,
			shape{{sell, call, 1}, {buy, put, 10}, {sell, put, 10}, {buy, call, 1}},
			func(k []float64, cost float64) bool {
				return k[2] < k[1] && k[1] <= k[0] && k[0]-k[1] <= 0.05*40+1e-9 && k[3] > k[0] && cost <= 0
			}},
		{strategy.Hexabox, chart.Range, rich, usualDay,
			shape{{buy, put, 1}, {sell, put, 1}, {sell, put, 1}, {buy, call, 1}, {sell, call, 1}, {sell, call, 1}, {buy, call, 1}},
			// A put slide below and a call slide above, with a far call so that
			// a rally cannot lose without limit.
			func(k []float64, cost float64) bool {
				return k[0] > k[1] && k[1] > k[2] && k[3] < k[4] && k[4] < k[5] && k[5] < k[6]
			}},
		{strategy.BoosterVertical, chart.Uptrend, rich, usualDay,
			shape{{buy, stock, 1}, {buy, call, 1}, {sell, call, 2}},
			func(k []float64, cost float64) bool { return k[1] < 40 && k[2] >= 40 }},
		{strategy.BoosterReverse, chart.Uptrend, rich, usualDay,
			shape{{buy, put, 1}, {sell, put, 2}},
			func(k []float64, cost float64) bool { return k[0] > k[1] && math.Abs(k[1]-40) <= 1 && cost <= 0 }},
	} {
		s := skewed(situation(tt.regime, tt.rank))
		s.Chart.Indicators.ATR = new(tt.atr)
		ideas := strategy.Suggest(s)
		i := slices.IndexFunc(ideas, func(i strategy.Idea) bool { return i.Structure == tt.structure })
		if i < 0 {
			t.Errorf("%s: not among %v", tt.structure, structures(ideas))
			continue
		}
		idea := ideas[i]
		if !tt.shape.matches(idea.Legs) || !tt.check(strikes(idea.Legs), idea.Legs.Cost()) {
			t.Errorf("%s: legs %+v, cost %v", tt.structure, idea.Legs, idea.Legs.Cost())
		}
		if loss, limited := idea.Legs.MaxLoss(); !limited || loss <= 0 {
			t.Errorf("%s: max loss %v, limited %v", tt.structure, loss, limited)
		}
		if !idea.Plan.ExitBy.Before(idea.Expiry) {
			t.Errorf("%s: exit by %s", tt.structure, idea.Plan.ExitBy)
		}
	}
}

// TestEquityButterflyEarnsMoreThanItsWidth: the credit must exceed the
// distance between the calls, or a rally costs more than the shares give.
func TestEquityButterflyEarnsMoreThanItsWidth(t *testing.T) {
	idea := find(t, strategy.Suggest(situation(chart.Range, rich)), strategy.EquityButterfly)
	l := idea.Legs
	if credit := 2*l[1].Price - l[2].Price; credit <= l[2].Strike-l[1].Strike {
		t.Errorf("credit %v, width %v", credit, l[2].Strike-l[1].Strike)
	}
}

// TestMonsterNeedsAStrongMove: like the Boi, the Monster Slide loses at a
// target inside its valley. The fence sells its call in the money, so a
// moderate fall is enough for it.
func TestMonsterNeedsAStrongMove(t *testing.T) {
	s := skewed(situation(chart.Uptrend, cheap))
	s.Chart.Indicators.ATR = new(usualDay)
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.MonsterSlide) {
		t.Errorf("a near target: %v", got)
	}
	s.Chart.Indicators.ATR = new(farMove)
	monster := find(t, strategy.Suggest(s), strategy.MonsterSlide)
	if p := monster.Plan; p.Danger == nil || *p.Danger != monster.Legs[1].Strike {
		t.Errorf("monster valley: %+v", p)
	}
}

// skewed makes calls far out of the money cheaper, as in real chains: a flat
// volatility prices them too high for a Monster Slide.
func skewed(s strategy.Situation) strategy.Situation {
	for i, o := range s.Options {
		if o.Kind == pricing.Call && o.Strike >= 43 {
			s.Options[i].Close *= 0.4
		}
	}
	return s
}
