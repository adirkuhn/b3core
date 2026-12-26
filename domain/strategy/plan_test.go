package strategy_test

import (
	"math"
	"slices"
	"testing"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

func find(t *testing.T, ideas []strategy.Idea, structure strategy.Structure) strategy.Idea {
	t.Helper()
	for _, i := range ideas {
		if i.Structure == structure {
			return i
		}
	}
	t.Fatalf("no %s in %v", structure, structures(ideas))
	return strategy.Idea{}
}

func TestDebitSpreadsFollowTheRules(t *testing.T) {
	for regime, structure := range map[chart.Regime]strategy.Structure{
		chart.Uptrend: strategy.BullCallSpread, chart.Downtrend: strategy.BearPutSpread,
	} {
		idea := find(t, strategy.Suggest(situation(regime, 0.1)), structure)
		if n := calendar.SessionsBetween(friday, idea.Expiry); n < strategy.DefaultRules.DebitMinSessions {
			t.Errorf("%s: %d sessions to the expiry", structure, n)
		}
		cost, width := idea.Legs.Cost(), math.Abs(idea.Legs[0].Strike-idea.Legs[1].Strike)
		if cost <= 0 || cost > width/4 {
			t.Errorf("%s: cost %v for a width of %v", structure, cost, width)
		}
		p := idea.Plan
		if p.MaxCost == nil || !near(*p.MaxCost, width/4) || p.TakeProfit == nil || !near(*p.TakeProfit, 2*cost) ||
			p.PartialAt == nil || !near(*p.PartialAt, 1.5*cost) || !p.ExitBy.Equal(calendar.SessionsBefore(idea.Expiry, 5)) {
			t.Errorf("%s: plan %+v for a cost of %v", structure, p, cost)
		}
		// Of the spreads within the share, the one nearest to the money.
		if bought := idea.Legs[0].Strike; math.Abs(bought-40) > 3 {
			t.Errorf("%s: bought strike %v is far from the money", structure, bought)
		}
	}
}

func TestNoDebitSpreadAboveTheShare(t *testing.T) {
	s := situation(chart.Uptrend, 0.1)
	s.Rules.MaxDebitShare = 0.01
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.BullCallSpread) {
		t.Errorf("ideas = %v", got)
	}
}

func TestEveryIdeaHasAPlan(t *testing.T) {
	for _, regime := range []chart.Regime{chart.Uptrend, chart.Downtrend, chart.Range} {
		for _, rank := range []float64{0.1, 0.5, 0.9} {
			for _, idea := range strategy.Suggest(situation(regime, rank)) {
				if !idea.Plan.ExitBy.Before(idea.Expiry) || idea.Plan.ExitBy.Before(friday) {
					t.Errorf("%s: exit by %s for the expiry %s", idea.Structure, idea.Plan.ExitBy, idea.Expiry)
				}
				// A call sold alone earns on the margin it ties up.
				if _, limited := idea.Legs.MaxProfit(); limited != (idea.Returns != nil) {
					t.Errorf("%s: returns %+v", idea.Structure, idea.Returns)
				}
			}
		}
	}
}

func TestRateTrade(t *testing.T) {
	s := situation(chart.Range, 0.9)
	idea := find(t, strategy.Suggest(s), strategy.RateTrade)
	stock, call := idea.Legs[0], idea.Legs[1]
	if len(idea.Legs) != 2 || stock.Instrument != strategy.Stock || stock.Side != strategy.Buy ||
		call.Instrument != strategy.Call || call.Side != strategy.Sell || call.Strike >= 40 {
		t.Fatalf("legs = %+v", idea.Legs)
	}
	gross := (call.Strike + call.Price - 40) / (40 - call.Price)
	// Net of the fees of B3: the share bought, the call sold and exercised.
	fees := strategy.DefaultRules.Fees
	entry := 40*fees.Stock + call.Price*fees.Option
	yield := (call.Strike + call.Price - 40 - entry - call.Strike*fees.Stock) / (40 - call.Price + entry)
	if idea.Returns == nil || !near(idea.Returns.Max, yield) || gross < strategy.DefaultRules.RateMinYield {
		t.Errorf("returns = %+v, want a yield of %v", idea.Returns, yield)
	}
	if idea.Plan.Protection == nil || !near(*idea.Plan.Protection, call.Price/40) {
		t.Errorf("protection = %v", idea.Plan.Protection)
	}
	if !near(*idea.Levels.StopLower, 40-call.Price) || !near(*idea.Levels.TargetUpper, call.Strike) {
		t.Errorf("levels = %+v", idea.Levels)
	}
	// No other call in the money of that expiry yields enough with more protection.
	for _, o := range s.Options {
		if o.Kind == pricing.Call && o.Expiry.Equal(idea.Expiry) && o.Strike < 40 && o.Close > call.Price &&
			(o.Strike+o.Close-40)/(40-o.Close) >= strategy.DefaultRules.RateMinYield {
			t.Errorf("strike %v yields enough with more protection than %v", o.Strike, call.Strike)
		}
	}
}

func TestRateTradeNeedsItsYieldAndNoDowntrend(t *testing.T) {
	s := situation(chart.Range, 0.9)
	s.Rules.RateMinYield = 0.5
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.RateTrade) {
		t.Errorf("too little yield: %v", got)
	}
	for _, regime := range []chart.Regime{chart.Downtrend, chart.BearishReversal} {
		if got := structures(strategy.Suggest(situation(regime, 0.9))); slices.Contains(got, strategy.RateTrade) {
			t.Errorf("%s: %v", regime, got)
		}
	}
}

func TestBollingerReentrySuggestsADebitSpread(t *testing.T) {
	for direction, structure := range map[chart.Direction]strategy.Structure{
		chart.Bullish: strategy.BullCallSpread, chart.Bearish: strategy.BearPutSpread,
	} {
		s := atLevel(situation(chart.Range, 0.1), direction)
		s.Chart.Setups = []chart.Setup{{Name: chart.BollingerReentry, Direction: direction, Date: friday}}
		idea := find(t, strategy.Suggest(s), structure)
		// While options are rich the setup sells a spread instead, and at a
		// fair volatility it does both.
		credit := map[chart.Direction]strategy.Structure{chart.Bullish: strategy.BullPutSpread, chart.Bearish: strategy.BearCallSpread}[direction]
		rich := atLevel(situation(chart.Range, 0.9), direction)
		rich.Chart.Setups = s.Chart.Setups
		got := strategy.Suggest(rich)
		if slices.Contains(structures(got), structure) {
			t.Errorf("options are not bought while rich: %v", structures(got))
		}
		if sold := find(t, got, credit); sold.Plan.Trigger != chart.BollingerReentry {
			t.Errorf("%s: trigger %q", credit, sold.Plan.Trigger)
		}
		fair := atLevel(situation(chart.Range, 0.4), direction)
		fair.Chart.Setups = s.Chart.Setups
		both := strategy.Suggest(fair)
		find(t, both, structure)
		find(t, both, credit)
		if idea.Plan.Trigger != chart.BollingerReentry {
			t.Errorf("%s: trigger %q", structure, idea.Plan.Trigger)
		}
		s.Chart.Setups[0].Date = calendar.PreviousSession(friday)
		if got := structures(strategy.Suggest(s)); slices.Contains(got, structure) {
			t.Errorf("a setup of an earlier session: %v", got)
		}
	}
}

// atLevel puts the price within an ATR of the support for a bullish setup,
// or of the resistance for a bearish one.
func atLevel(s strategy.Situation, d chart.Direction) strategy.Situation {
	if d == chart.Bearish {
		s.Chart.Resistance = s.Spot + 0.5
	} else {
		s.Chart.Support = s.Spot - 0.5
	}
	return s
}

// TestSetupsCountOnlyAtALevel: context, location, target, trigger. A setup
// in the middle of the range is noise; at a support, a resistance or a wall
// of open options it is a trigger.
func TestSetupsCountOnlyAtALevel(t *testing.T) {
	for direction, structure := range map[chart.Direction]strategy.Structure{
		chart.Bullish: strategy.BullCallSpread, chart.Bearish: strategy.BearPutSpread,
	} {
		s := situation(chart.Range, 0.1) // support 39 and resistance 43 are more than an ATR of 0.8 away
		s.Chart.Setups = []chart.Setup{{Name: chart.BollingerReentry, Direction: direction, Date: friday}}
		if got := structures(strategy.Suggest(s)); slices.Contains(got, structure) {
			t.Errorf("%s away from any level: %v", direction, got)
		}
		// A wall of open options next to the price is a level too.
		wall, kind := 40.0, pricing.Put
		if direction == chart.Bearish {
			kind = pricing.Call
		}
		for i, o := range s.Options {
			if o.Kind == kind && o.Strike == wall {
				s.Options[i].OpenInterest = new(int64(50_000))
			} else {
				s.Options[i].OpenInterest = new(int64(10))
			}
		}
		idea := find(t, strategy.Suggest(s), structure)
		if idea.Plan.Trigger != chart.BollingerReentry {
			t.Errorf("%s at a wall: trigger %q", structure, idea.Plan.Trigger)
		}
	}
}

func TestReturns(t *testing.T) {
	const sessions, selic = 21, 0.1365
	cdi := math.Pow(1+selic, sessions/252.0) - 1
	for _, tt := range []struct {
		name    string
		legs    strategy.Position
		capital float64
		max     float64
	}{
		{"debit spread", strategy.Position{option(strategy.Buy, strategy.Call, 40, 0.5), option(strategy.Sell, strategy.Call, 41, 0.25)}, 0.25, 3},
		{"credit spread", strategy.Position{option(strategy.Sell, strategy.Put, 40, 0.5), option(strategy.Buy, strategy.Put, 39, 0.2)}, 0.7, 0.3 / 0.7},
		{"covered call", strategy.Position{{Side: strategy.Buy, Instrument: strategy.Stock, Price: 40, Quantity: 1},
			option(strategy.Sell, strategy.Call, 42, 1)}, 39, 3.0 / 39},
	} {
		got, ok := strategy.ReturnsOf(tt.legs, sessions, selic, strategy.Charges{})
		if !ok || !near(got.Capital, tt.capital) || !near(got.Max, tt.max) || !near(got.CDIPeriod, cdi) ||
			!near(got.CDIShare, tt.max/cdi) || got.PerYear == nil || !near(*got.PerYear, math.Pow(1+tt.max, 252.0/sessions)-1) {
			t.Errorf("%s: %+v, %v", tt.name, got, ok)
		}
	}
	unlimited := strategy.Position{option(strategy.Buy, strategy.Call, 40, 1)}
	if _, ok := strategy.ReturnsOf(unlimited, sessions, selic, strategy.Charges{}); ok {
		t.Error("returns of an unlimited profit")
	}
	// A cheap spread a session before its expiry earns too much to compound
	// over a year: the yearly figure is left out rather than infinite.
	cheap := strategy.Position{option(strategy.Buy, strategy.Call, 40, 0.06), option(strategy.Sell, strategy.Call, 42, 0.01)}
	if got, ok := strategy.ReturnsOf(cheap, 1, selic, strategy.Charges{}); !ok || got.PerYear != nil || math.IsInf(got.CDIShare, 0) || math.IsNaN(got.CDIShare) {
		t.Errorf("cheap spread: %+v, %v", got, ok)
	}
	losing := strategy.Position{option(strategy.Buy, strategy.Call, 40, 1.5), option(strategy.Sell, strategy.Call, 41, 0.2)}
	if _, ok := strategy.ReturnsOf(losing, sessions, selic, strategy.Charges{}); ok {
		t.Error("returns of a position that cannot earn")
	}
}

// TestCallBackspread: the Boi sells one call near the money and buys two
// above, leaves ten sessions before the expiry and marks where it loses most.
// TestPutBackspread is the bearish Boi: one put sold near the money, two
// bought below, only for a fall past the valley while options are cheap.
func TestPutBackspread(t *testing.T) {
	s := situation(chart.Downtrend, 0.1)
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.PutBackspread) {
		t.Errorf("a target two usual days away is in the valley: %v", got)
	}
	s.Chart.Indicators.ATR = new(5.0) // a target of 30, past the valley
	idea := find(t, strategy.Suggest(s), strategy.PutBackspread)
	sold, bought := idea.Legs[0], idea.Legs[1]
	if len(idea.Legs) != 2 || sold.Side != strategy.Sell || bought.Quantity != 2 || sold.Instrument != strategy.Put ||
		bought.Instrument != strategy.Put || bought.Strike >= sold.Strike {
		t.Fatalf("legs = %+v", idea.Legs)
	}
	loss, _ := idea.Legs.MaxLoss()
	if p := idea.Plan; p.Danger == nil || *p.Danger != bought.Strike || !near(idea.Legs.ProfitAt(*p.Danger), -loss) ||
		!p.ExitBy.Equal(calendar.SessionsBefore(idea.Expiry, 10)) {
		t.Errorf("plan %+v, max loss %v", p, loss)
	}
	if idea.Levels.TargetLower == nil || idea.Legs.ProfitAt(*idea.Levels.TargetLower) <= 0 || idea.Legs.ProfitAt(0) <= 0 {
		t.Errorf("levels %+v", idea.Levels)
	}
}

// TestFence protects the share from the put bought down to the put sold,
// paid for by that put and a call above.
func TestFence(t *testing.T) {
	idea := find(t, strategy.Suggest(situation(chart.Downtrend, 0.4)), strategy.Fence)
	share, put, floor, call := idea.Legs[0], idea.Legs[1], idea.Legs[2], idea.Legs[3]
	if share.Instrument != strategy.Stock || put.Side != strategy.Buy || floor.Side != strategy.Sell || call.Side != strategy.Sell ||
		!(floor.Strike < put.Strike && put.Strike < 40 && call.Strike > 40) {
		t.Fatalf("legs = %+v", idea.Legs)
	}
	// Flat between the strikes of the puts, and it gains up to the call.
	if !near(idea.Legs.ProfitAt(put.Strike), idea.Legs.ProfitAt(floor.Strike)) || idea.Legs.ProfitAt(call.Strike) <= idea.Legs.ProfitAt(40) {
		t.Errorf("profits %v %v %v", idea.Legs.ProfitAt(floor.Strike), idea.Legs.ProfitAt(put.Strike), idea.Legs.ProfitAt(call.Strike))
	}
	if *idea.Levels.StopLower != floor.Strike || *idea.Levels.TargetUpper != call.Strike {
		t.Errorf("levels %+v", idea.Levels)
	}
}

func TestCallBackspread(t *testing.T) {
	s := situation(chart.Uptrend, 0.1)
	s.Chart.Indicators.ATR = new(5.0) // a target of 50, past the valley
	idea := find(t, strategy.Suggest(s), strategy.CallBackspread)
	sold, bought := idea.Legs[0], idea.Legs[1]
	if len(idea.Legs) != 2 || sold.Side != strategy.Sell || sold.Quantity != 1 || bought.Side != strategy.Buy ||
		bought.Quantity != 2 || sold.Instrument != strategy.Call || bought.Instrument != strategy.Call ||
		bought.Strike <= sold.Strike || math.Abs(sold.Strike-40) > 2 {
		t.Fatalf("legs = %+v", idea.Legs)
	}
	if !idea.Expiry.Equal(calendar.Date(2027, 2, 19)) {
		t.Errorf("expiry %s, want the first at least 30 sessions away", idea.Expiry)
	}
	p := idea.Plan
	if !p.ExitBy.Equal(calendar.SessionsBefore(idea.Expiry, 10)) {
		t.Errorf("exit by %s", p.ExitBy)
	}
	loss, _ := idea.Legs.MaxLoss()
	if p.Danger == nil || *p.Danger != bought.Strike || !near(idea.Legs.ProfitAt(*p.Danger), -loss) {
		t.Errorf("danger %v, max loss %v", p.Danger, loss)
	}
	if _, limited := idea.Legs.MaxProfit(); limited || idea.Returns != nil {
		t.Errorf("the profit has no limit: returns %+v", idea.Returns)
	}
	target := idea.Levels.TargetUpper
	if target == nil || p.ProfitAtTarget == nil || !near(*p.ProfitAtTarget, idea.Legs.ProfitAt(*target)) || *p.ProfitAtTarget <= 0 {
		t.Errorf("target %v, profit at target %v", target, p.ProfitAtTarget)
	}
}

// TestNoBoiThatLosesAtItsTarget: a Boi pays only past its upper break-even, so
// it is not suggested when the target is short of it.
func TestNoBoiThatLosesAtItsTarget(t *testing.T) {
	for _, atr := range []float64{0.8, 2} { // targets of 42 and 44, in the valley
		s := situation(chart.Uptrend, 0.1)
		s.Chart.Indicators.ATR = new(atr)
		if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.CallBackspread) {
			t.Errorf("ATR %v: %v", atr, got)
		}
	}
}

// TestRSISetupsSuggestADebitSpread: a divergence turns at a level like a
// re-entry. An early breakout of the RSI follows the move through it, so it
// counts below the resistance when bullish and above the support when bearish.
func TestRSISetupsSuggestADebitSpread(t *testing.T) {
	for direction, structure := range map[chart.Direction]strategy.Structure{
		chart.Bullish: strategy.BullCallSpread, chart.Bearish: strategy.BearPutSpread,
	} {
		opposite := chart.Bearish
		if direction == chart.Bearish {
			opposite = chart.Bullish
		}
		s := atLevel(situation(chart.Range, 0.1), direction)
		s.Chart.Setups = []chart.Setup{{Name: chart.RSIDivergence, Direction: direction, Date: friday}}
		if idea := find(t, strategy.Suggest(s), structure); idea.Plan.Trigger != chart.RSIDivergence {
			t.Errorf("divergence %s: trigger %q", direction, idea.Plan.Trigger)
		}
		early := []chart.Setup{{Name: chart.RSIEarlyBreakout, Direction: direction, Date: friday}}
		s.Chart.Setups = early
		if got := structures(strategy.Suggest(s)); slices.Contains(got, structure) {
			t.Errorf("early breakout %s at the level it turns at: %v", direction, got)
		}
		s = atLevel(situation(chart.Range, 0.1), opposite)
		s.Chart.Setups = early
		if idea := find(t, strategy.Suggest(s), structure); idea.Plan.Trigger != chart.RSIEarlyBreakout {
			t.Errorf("early breakout %s: trigger %q", direction, idea.Plan.Trigger)
		}
		// Of two setups of the session, the one at its level counts.
		s.Chart.Setups = []chart.Setup{early[0], {Name: chart.BollingerReentry, Direction: direction, Date: friday}}
		s.Chart.Setups[0], s.Chart.Setups[1] = s.Chart.Setups[1], s.Chart.Setups[0]
		if idea := find(t, strategy.Suggest(s), structure); idea.Plan.Trigger != chart.RSIEarlyBreakout {
			t.Errorf("two setups %s: trigger %q", direction, idea.Plan.Trigger)
		}
	}
}

// TestAFalseBreakoutCallsForAFence: tops come from false breakouts, so the
// test of the top sets up a leveraged fence, and of the bottom a SIGO.
func TestAFalseBreakoutCallsForAFence(t *testing.T) {
	for direction, structure := range map[chart.Direction]strategy.Structure{
		chart.Bearish: strategy.LeveragedFence, chart.Bullish: strategy.Sigo,
	} {
		for _, rank := range []float64{0.1, 0.9} {
			s := atLevel(situation(chart.Range, rank), direction)
			s.Chart.Setups = []chart.Setup{{Name: chart.FalseBreakout, Direction: direction, Date: friday, Level: new(40.0)}}
			ideas, rejected := strategy.Consider(s)
			if !slices.ContainsFunc(ideas, func(i strategy.Idea) bool { return i.Structure == structure && i.Plan.Trigger == chart.FalseBreakout }) &&
				!slices.ContainsFunc(rejected, func(r strategy.Rejection) bool { return r.Structure == structure }) {
				t.Errorf("%s at rank %v: %s not tried", direction, rank, structure)
			}
		}
	}
}
