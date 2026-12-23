package strategy_test

import (
	"math"
	"slices"
	"testing"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// calendarSpread sells a near call at 40 and buys a call at 40 that lives
// two months longer: a horizontal spread.
func calendarSpread() strategy.Position {
	later := &strategy.Later{Expiry: calendar.Date(2027, 3, 19), Years: 40.0 / 252, Volatility: 0.3, Rate: pricing.ContinuousRate(0.1365)}
	return strategy.Position{
		{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDA40", Strike: 40, Price: 1.4, Quantity: 1},
		{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "ABCDC40", Strike: 40, Price: 3.1, Quantity: 1, Later: later},
	}
}

// TestLaterLegsKeepTheirTimeValue: at the near expiry a leg that expires later
// is worth its model price, not its intrinsic value.
func TestLaterLegsKeepTheirTimeValue(t *testing.T) {
	p := calendarSpread()
	model := pricing.Option{Kind: pricing.Call, Spot: 40, Strike: 40, Years: 40.0 / 252, Rate: pricing.ContinuousRate(0.1365)}
	want := model.Price(0.3) - 3.1 + 1.4
	if got := p.ProfitAt(40); math.Abs(got-want) > 1e-9 {
		t.Errorf("profit at 40 = %v, want %v", got, want)
	}
	// Far from the strike both calls are worth about the same, so the spread
	// loses about what it cost.
	if got := p.ProfitAt(10); math.Abs(got+1.7) > 0.01 {
		t.Errorf("profit at 10 = %v", got)
	}
	profit, limited := p.MaxProfit()
	if !limited || math.Abs(profit-p.ProfitAt(40)) > 0.01 {
		t.Errorf("max profit = %v, %v", profit, limited)
	}
	loss, limited := p.MaxLoss()
	if !limited || loss > 1.7+1e-9 || loss < 1.6 {
		t.Errorf("max loss = %v, %v", loss, limited)
	}
	// Two break-evens around the strike, where the profit is zero.
	b := p.Breakevens()
	if len(b) != 2 || b[0] >= 40 || b[1] <= 40 {
		t.Fatalf("break-evens = %v", b)
	}
	for _, at := range b {
		if math.Abs(p.ProfitAt(at)) > 1e-6 {
			t.Errorf("profit at break-even %v = %v", at, p.ProfitAt(at))
		}
	}
}

// nearCeiling and nearFloor put the price within an ATR of the resistance or
// of the support.
func nearCeiling(s strategy.Situation) strategy.Situation {
	s.Chart.Resistance = s.Spot + 0.5
	return s
}

func nearFloor(s strategy.Situation) strategy.Situation {
	s.Chart.Support = s.Spot - 0.5
	return s
}

// TestTwoExpiryStructures checks which legs expire later, and the rule on
// the money of each.
func TestTwoExpiryStructures(t *testing.T) {
	near, later := calendar.Date(2027, 1, 22), calendar.Date(2027, 2, 19)
	for _, tt := range []struct {
		structure strategy.Structure
		regime    chart.Regime
		place     func(strategy.Situation) strategy.Situation
		shape     shape
		// late tells which legs expire later.
		late  []bool
		check func(k []float64, cost float64) bool
	}{
		{strategy.DiagonalBooster, chart.Uptrend, nearCeiling,
			shape{{buy, stock, 1}, {sell, call, 2}, {buy, call, 1}}, []bool{false, false, true},
			func(k []float64, cost float64) bool { return math.Abs(k[1]-40) <= 1 && k[2] < k[1] }},
		{strategy.HorizontalCallBooster, chart.Range, nearCeiling,
			shape{{buy, stock, 1}, {sell, call, 2}, {buy, call, 1}}, []bool{false, false, true},
			func(k []float64, cost float64) bool { return k[1] == k[2] && cost < 40 }},
		{strategy.HorizontalPutBooster, chart.Range, nearFloor,
			shape{{sell, put, 2}, {buy, put, 1}}, []bool{false, true},
			func(k []float64, cost float64) bool { return k[0] == k[1] && cost < 0 }},
		{strategy.ReverseDiagonalBooster, chart.Uptrend, nearFloor,
			shape{{sell, put, 2}, {buy, put, 1}}, []bool{false, true},
			func(k []float64, cost float64) bool { return k[1] > k[0] && cost <= 0 }},
		{strategy.TimeSlide, chart.Uptrend, nearFloor,
			shape{{buy, put, 1}, {sell, put, 1}, {sell, put, 1}}, []bool{true, false, false},
			func(k []float64, cost float64) bool { return k[0] > 40 && k[0] > k[1] && k[1] > k[2] && k[2] <= 39.5 }},
		{strategy.SlideLeao, chart.Uptrend, nearFloor,
			shape{{buy, put, 1}, {sell, put, 1}, {sell, put, 1}}, []bool{true, true, false},
			func(k []float64, cost float64) bool {
				return k[0] > 40 && k[1] < k[0] && k[2] < k[1] && k[2] < 40 && cost <= 0
			}},
	} {
		s := tt.place(situation(tt.regime, rich))
		idea := find(t, strategy.Suggest(s), tt.structure)
		if !tt.shape.matches(idea.Legs) || !tt.check(strikes(idea.Legs), idea.Legs.Cost()) {
			t.Errorf("%s: legs %+v, cost %v", tt.structure, idea.Legs, idea.Legs.Cost())
		}
		for i, l := range idea.Legs {
			if (l.Later != nil) != tt.late[i] || l.Later != nil && (!l.Later.Expiry.Equal(later) || l.Later.Volatility != 0.3) {
				t.Errorf("%s: leg %d later %+v", tt.structure, i, l.Later)
			}
		}
		if !idea.Expiry.Equal(near) || !idea.Plan.ExitBy.Before(near) {
			t.Errorf("%s: expiry %s, exit by %s", tt.structure, idea.Expiry, idea.Plan.ExitBy)
		}
		if loss, limited := idea.Legs.MaxLoss(); !limited || loss <= 0 {
			t.Errorf("%s: max loss %v, limited %v", tt.structure, loss, limited)
		}
	}
}

// TestTwoExpiryStructuresNeedALevel: call versions sell near a ceiling, put
// versions near a floor. In the middle of the range there is none.
func TestTwoExpiryStructuresNeedALevel(t *testing.T) {
	for _, regime := range []chart.Regime{chart.Uptrend, chart.Range} {
		got := structures(strategy.Suggest(situation(regime, rich)))
		for _, structure := range []strategy.Structure{strategy.DiagonalBooster, strategy.HorizontalCallBooster,
			strategy.HorizontalPutBooster, strategy.ReverseDiagonalBooster, strategy.TimeSlide, strategy.SlideLeao} {
			if slices.Contains(got, structure) {
				t.Errorf("%s in the middle of the range: %v", structure, got)
			}
		}
	}
	// Near a floor, no call version.
	got := structures(strategy.Suggest(nearFloor(situation(chart.Range, rich))))
	if slices.Contains(got, strategy.HorizontalCallBooster) || !slices.Contains(got, strategy.HorizontalPutBooster) {
		t.Errorf("near a floor: %v", got)
	}
}

// TestCurve: a position with later legs is drawn from points, since its
// result is not straight between strikes. One without them needs none.
func TestCurve(t *testing.T) {
	p := calendarSpread()
	curve := p.Curve()
	if len(curve) < 100 || curve[0].Price > 20 || curve[len(curve)-1].Price < 60 {
		t.Fatalf("curve from %+v to %+v, %d points", curve[0], curve[len(curve)-1], len(curve))
	}
	for _, c := range curve {
		if c.Profit != p.ProfitAt(c.Price) {
			t.Fatalf("point %+v, profit %v", c, p.ProfitAt(c.Price))
		}
	}
	// The peak is at the strike, so the curve passes through it.
	if !slices.ContainsFunc(curve, func(c strategy.CurvePoint) bool { return c.Price == 40 }) {
		t.Error("no point at the strike")
	}
	if got := calendarSpread()[:1].Curve(); got != nil {
		t.Errorf("one expiry: %d points", len(got))
	}
}

// TestHorizontalTakesAStrikeOfBothExpiries: when the strike nearest to the
// money does not trade later, the next one that does is used.
func TestHorizontalTakesAStrikeOfBothExpiries(t *testing.T) {
	s := nearFloor(situation(chart.Range, rich))
	later := calendar.Date(2027, 2, 19)
	first := find(t, strategy.Suggest(s), strategy.HorizontalPutBooster).Legs[0].Strike
	s.Options = slices.DeleteFunc(s.Options, func(o market.OptionQuote) bool {
		return o.Expiry.Equal(later) && o.Strike == first
	})
	legs := find(t, strategy.Suggest(s), strategy.HorizontalPutBooster).Legs
	if legs[0].Strike == first || legs[0].Strike != legs[1].Strike || math.Abs(legs[0].Strike-first) > 1 {
		t.Errorf("strikes %v after %v left", strikes(legs), first)
	}
}
