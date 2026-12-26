package strategy_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// withLongBoth adds calls and puts about six months away.
func withLongBoth(s strategy.Situation) strategy.Situation {
	years := float64(calendar.SessionsBetween(friday, june)) / 252
	for strike := 30.0; strike <= 50; strike++ {
		for _, kind := range []pricing.Kind{pricing.Call, pricing.Put} {
			model := pricing.Option{Kind: kind, Spot: 40, Strike: strike, Years: years, Rate: pricing.ContinuousRate(0.1365)}
			s.Options = append(s.Options, market.OptionQuote{Ticker: "ABCDL", Underlying: "ABCD4", Date: friday, Expiry: june,
				Kind: kind, Strike: strike, Close: model.Price(0.3), Trades: 10,
				Valuation: &market.Valuation{Volatility: 0.3, Greeks: model.Greeks(0.3)}})
		}
	}
	return s
}

func later(l strategy.Leg) bool { return l.Later != nil }

// TestStructuresOfTheChat checks the legs and the money of the structures
// taken from the chat of the course, each in the situation that calls for it.
func TestStructuresOfTheChat(t *testing.T) {
	for _, tt := range []struct {
		structure strategy.Structure
		regime    chart.Regime
		rank      float64
		long      bool
		shape     shape
		check     func(legs strategy.Position, cost float64) bool
	}{
		{strategy.ITMGut, chart.Range, rich, false,
			shape{{sell, call, 1}, {sell, put, 1}, {buy, call, 1}},
			// Both sold in the money, the call below the put, for more than
			// the wing: within it the position earns the difference.
			func(l strategy.Position, cost float64) bool {
				wing := l[1].Strike - l[0].Strike
				return l[0].Strike < 40 && l[1].Strike > 40 && wing >= 0.8 && wing <= 2.4 && -cost > wing && l[2].Strike > l[1].Strike
			}},
		{strategy.CoveredGut, chart.Range, rich, false,
			shape{{sell, call, 1}, {sell, put, 1}, {buy, put, 1}, {buy, call, 1}},
			// The put bought at the strike of the call covers the fall.
			func(l strategy.Position, cost float64) bool {
				return l[2].Strike == l[0].Strike && l[0].Strike < l[1].Strike && cost < 0
			}},
		{strategy.LeveragedSeagull, chart.Uptrend, rich, false,
			shape{{sell, put, 1}, {buy, call, 10}, {sell, call, 10}},
			func(l strategy.Position, cost float64) bool {
				return l[1].Strike >= l[0].Strike && l[2].Strike > l[1].Strike && cost <= 0
			}},
		{strategy.LockedSeagull, chart.Uptrend, rich, false,
			shape{{sell, put, 1}, {buy, call, 10}, {sell, call, 10}, {buy, put, 1}},
			// A cheap put far below locks the put sold.
			func(l strategy.Position, cost float64) bool { return l[3].Strike < l[0].Strike && cost <= 0 }},
		{strategy.TLAD, chart.Range, rich, false,
			shape{{sell, call, 2}, {buy, call, 1}, {sell, put, 2}, {buy, put, 1}, {buy, call, 1}},
			func(l strategy.Position, cost float64) bool {
				k := l[0].Strike
				return later(l[1]) && later(l[3]) && !later(l[0]) && l[1].Strike == k && l[2].Strike == k && l[3].Strike == k &&
					l[4].Strike > k && !later(l[4])
			}},
		{strategy.Atlas, chart.Range, rich, false,
			shape{{sell, call, 2}, {buy, call, 1}, {sell, put, 2}, {buy, put, 1}, {buy, call, 1}, {buy, put, 1}},
			// The TLAD with its wings bought in the near expiry.
			func(l strategy.Position, cost float64) bool {
				k := l[0].Strike
				return later(l[1]) && later(l[3]) && l[4].Strike > k && l[5].Strike < k && !later(l[4]) && !later(l[5])
			}},
		{strategy.StrangleLongPut, chart.Range, fair, true,
			shape{{sell, call, 5}, {buy, put, 9}, {buy, call, 5}},
			// 1.8 puts months away for each call of the month, near the money.
			func(l strategy.Position, cost float64) bool {
				return !later(l[0]) && later(l[1]) && math.Abs(l[0].Strike-40) <= 1 && math.Abs(l[1].Strike-40) <= 1 && l[2].Strike > l[0].Strike
			}},
		{strategy.PMCC, chart.Uptrend, fair, true,
			shape{{buy, call, 1}, {sell, call, 1}},
			// A deep call months away against a call of the month above the price.
			func(l strategy.Position, cost float64) bool {
				return later(l[0]) && !later(l[1]) && l[0].Strike < 40 && l[1].Strike > 40 && cost > 0
			}},
		{strategy.PMCP, chart.Downtrend, fair, true,
			shape{{buy, put, 1}, {sell, put, 1}},
			func(l strategy.Position, cost float64) bool {
				return later(l[0]) && !later(l[1]) && l[0].Strike > 40 && l[1].Strike < 40 && cost > 0
			}},
	} {
		s := situation(tt.regime, tt.rank)
		if tt.long {
			s = withLongBoth(s)
		}
		idea := find(t, strategy.Suggest(s), tt.structure)
		if !tt.shape.matches(idea.Legs) || !tt.check(idea.Legs, idea.Legs.Cost()) {
			t.Errorf("%s: legs %+v, cost %v", tt.structure, idea.Legs, idea.Legs.Cost())
		}
		if loss, limited := idea.Legs.MaxLoss(); !limited || loss <= 0 {
			t.Errorf("%s: max loss %v, limited %v", tt.structure, loss, limited)
		}
	}
}

func TestNoGutWithoutACreditLargerThanTheWing(t *testing.T) {
	s := situation(chart.Range, rich)
	// Options at their value in the money and nothing more: no gut pays.
	for i, o := range s.Options {
		intrinsic := math.Max(0, 40-o.Strike)
		if o.Kind == pricing.Put {
			intrinsic = math.Max(0, o.Strike-40)
		}
		s.Options[i].Close = intrinsic + 0.01
	}
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.ITMGut) {
		t.Errorf("a gut that earns less than its wing: %v", got)
	}
}

// TestABoxLendsAtTheRate: the box pays its width at the expiry whatever the
// price, so its cost tells a rate. It is an idea only above the Selic, net of
// the fees, at the prices of the book: the closes of four options traded at
// different times tell a rate nobody could lend at.
func TestABoxLendsAtTheRate(t *testing.T) {
	s := situation(chart.Range, fair)
	s.Rules.Fees = strategy.Fees{Option: 0.00134, Stock: 0.0003, Box: 0.00039}
	book := func(spread float64) {
		for i, o := range s.Options {
			bid, ask := o.Close-spread, o.Close+spread
			s.Options[i].Bid, s.Options[i].Ask = &bid, &ask
		}
	}
	book(0.0002)
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.Box) {
		t.Errorf("a box at the Selic: %v", got)
	}
	// The put bought above the price trades cheap: the box lends above it.
	for i, o := range s.Options {
		if o.Kind == pricing.Put && o.Strike == 41 {
			s.Options[i].Close -= 0.01
		}
	}
	book(0.0002)
	idea := find(t, strategy.Suggest(s), strategy.Box)
	l := idea.Legs
	want := shape{{buy, call, 1}, {sell, call, 1}, {buy, put, 1}, {sell, put, 1}}
	if !want.matches(l) || l[0].Strike != l[3].Strike || l[1].Strike != l[2].Strike || l[1].Strike <= l[0].Strike {
		t.Fatalf("legs %+v", l)
	}
	for _, leg := range l {
		o := quoteOf(t, s, leg, idea.Expiry)
		if want := *o.Ask; leg.Side == buy && leg.Price != want || leg.Side == sell && leg.Price != *o.Bid {
			t.Errorf("%s %s at %v, not at the book %v/%v", leg.Side, leg.Ticker, leg.Price, *o.Bid, *o.Ask)
		}
	}
	if idea.Plan.AnnualRate == nil || *idea.Plan.AnnualRate < 0.1365*1.02 || *idea.Plan.AnnualRate > 0.3 {
		t.Errorf("annual rate %v", idea.Plan.AnnualRate)
	}
	if idea.Returns == nil || idea.Returns.MinProfit == nil || idea.Returns.Fees <= 0 {
		t.Errorf("returns %+v: a box earns at every price, net of its fees", idea.Returns)
	}
	// The spread of the book eats the rate.
	book(0.01)
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.Box) {
		t.Errorf("a box across a wide book: %v", got)
	}
	// Without a book there is no price to lend at.
	for i := range s.Options {
		s.Options[i].Bid, s.Options[i].Ask = nil, nil
	}
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.Box) {
		t.Errorf("a box on the closes: %v", got)
	}
}

func quoteOf(t *testing.T, s strategy.Situation, l strategy.Leg, expiry time.Time) market.OptionQuote {
	t.Helper()
	for _, o := range s.Options {
		if o.Ticker == l.Ticker && o.Strike == l.Strike && (o.Kind == pricing.Put) == (l.Instrument == put) && o.Expiry.Equal(expiry) {
			return o
		}
	}
	t.Fatalf("no option %s", l.Ticker)
	return market.OptionQuote{}
}

func TestTheChatStructuresHaveLevels(t *testing.T) {
	for _, tt := range []struct {
		structure strategy.Structure
		s         strategy.Situation
		stopBelow bool
	}{
		{strategy.ITMGut, situation(chart.Range, rich), true},
		{strategy.LeveragedSeagull, situation(chart.Uptrend, rich), true},
		{strategy.PMCP, withLongBoth(situation(chart.Downtrend, fair)), false},
	} {
		l := find(t, strategy.Suggest(tt.s), tt.structure).Levels
		if tt.stopBelow && l.StopLower == nil || !tt.stopBelow && l.StopUpper == nil {
			t.Errorf("%s: levels %+v", tt.structure, l)
		}
	}
}

// TestStressLossEstimatesTheMargin: the worst loss at the expiry within a
// shock of the price, an estimate of the margin, not the one of B3.
func TestStressLossEstimatesTheMargin(t *testing.T) {
	short := strategy.Position{{Side: sell, Instrument: put, Strike: 40, Price: 1, Quantity: 1}}
	if got := short.StressLoss(40, 0.15); math.Abs(got-5) > 1e-9 {
		t.Errorf("short put: %v, want 5", got)
	}
	spread := strategy.Position{{Side: buy, Instrument: call, Strike: 40, Price: 2, Quantity: 1},
		{Side: sell, Instrument: call, Strike: 42, Price: 1, Quantity: 1}}
	if got := spread.StressLoss(40, 0.15); math.Abs(got-1) > 1e-9 {
		t.Errorf("debit spread: %v, want its cost", got)
	}
	covered := strategy.Position{{Side: buy, Instrument: put, Strike: 40, Price: 1, Quantity: 1},
		{Side: buy, Instrument: call, Strike: 40, Price: 1, Quantity: 1}}
	if got := covered.StressLoss(40, 0.15); math.Abs(got-2) > 1e-9 {
		t.Errorf("straddle: %v, want 2 at the strike", got)
	}
	idea := find(t, strategy.Suggest(situation(chart.Range, rich)), strategy.ITMGut)
	if idea.Plan.Margin == nil || *idea.Plan.Margin <= 0 {
		t.Errorf("gut margin %v", idea.Plan.Margin)
	}
}
