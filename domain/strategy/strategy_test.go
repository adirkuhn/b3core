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

func option(side strategy.Side, kind strategy.Instrument, strike, price float64) strategy.Leg {
	return strategy.Leg{Side: side, Instrument: kind, Strike: strike, Price: price, Quantity: 1}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestPayoff(t *testing.T) {
	share := strategy.Leg{Side: strategy.Buy, Instrument: strategy.Stock, Price: 40, Quantity: 1}
	unlimited := math.Inf(1)
	for name, tt := range map[string]struct {
		legs                  strategy.Position
		cost, maxProfit, loss float64
		breakevens            []float64
	}{
		"bull call spread": {strategy.Position{option("buy", "call", 40, 2), option("sell", "call", 44, 0.5)}, 1.5, 2.5, 1.5, []float64{41.5}},
		"bull put spread":  {strategy.Position{option("sell", "put", 38, 1), option("buy", "put", 35, 0.3)}, -0.7, 0.7, 2.3, []float64{37.3}},
		"iron condor": {strategy.Position{option("sell", "put", 38, 1), option("buy", "put", 36, 0.5), option("sell", "call", 42, 1),
			option("buy", "call", 44, 0.5)}, -1, 1, 1, []float64{37, 43}},
		"covered call": {strategy.Position{share, option("sell", "call", 42, 1)}, 39, 3, 39, []float64{39}},
		"collar":       {strategy.Position{share, option("buy", "put", 38, 1), option("sell", "call", 43, 1)}, 40, 3, 2, []float64{40}},
		"straddle":     {strategy.Position{option("buy", "call", 40, 2), option("buy", "put", 40, 1.5)}, 3.5, unlimited, 3.5, []float64{36.5, 43.5}},
		"naked call":   {strategy.Position{option("sell", "call", 40, 2)}, -2, 2, unlimited, []float64{42}},
	} {
		t.Run(name, func(t *testing.T) {
			profit, limited := tt.legs.MaxProfit()
			if limited == math.IsInf(tt.maxProfit, 1) || limited && !near(profit, tt.maxProfit) {
				t.Errorf("max profit = %v, %v, want %v", profit, limited, tt.maxProfit)
			}
			loss, limited := tt.legs.MaxLoss()
			if limited == math.IsInf(tt.loss, 1) || limited && !near(loss, tt.loss) {
				t.Errorf("max loss = %v, %v, want %v", loss, limited, tt.loss)
			}
			if !near(tt.legs.Cost(), tt.cost) || !slices.EqualFunc(tt.legs.Breakevens(), tt.breakevens, near) {
				t.Errorf("cost = %v, break-evens = %v", tt.legs.Cost(), tt.legs.Breakevens())
			}
		})
	}
}

func TestProbabilityOfProfit(t *testing.T) {
	prices := pricing.Distribution{Spot: 40, Years: 21.0 / 252, Rate: 0.13, Volatility: 0.3}
	above := prices.ProbabilityAbove
	straddle := strategy.Position{option("buy", "call", 40, 2), option("buy", "put", 40, 1.5)}
	condor := strategy.Position{option("sell", "put", 38, 1), option("buy", "put", 36, 0.5), option("sell", "call", 42, 1), option("buy", "call", 44, 0.5)}
	spread := strategy.Position{option("buy", "call", 40, 2), option("sell", "call", 44, 0.5)}
	for name, tt := range map[string]struct {
		legs strategy.Position
		want float64
	}{
		"above one price": {spread, above(41.5)},
		"outside two":     {straddle, 1 - above(36.5) + above(43.5)},
		"between two":     {condor, above(37) - above(43)},
		"certain loss":    {strategy.Position{option("buy", "call", 40, 1), option("sell", "call", 44, -4)}, 0},
		"certain profit":  {strategy.Position{option("buy", "call", 40, 1), option("sell", "call", 44, 2)}, 1},
	} {
		if got := tt.legs.ProbabilityOfProfit(prices); !near(got, tt.want) {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
}

var (
	friday = calendar.Date(2026, 12, 18)
)

// situation has a chain with strikes from 30 to 50, priced at 30% volatility,
// in three expiries: 17, 22 and 40 sessions away. The IV Rank and Percentile
// are both rank: 0.1 is cheap, 0.4 fair and 0.9 rich.
func situation(regime chart.Regime, rank float64) strategy.Situation {
	s := strategy.Situation{Date: friday, Spot: 40, Volatility: 0.3, Selic: 0.1365, Calendar: calendar.ContextOf(friday), Rules: strategy.DefaultRules,
		Rank:  &pricing.VolatilityRank{Value: rank, Percentile: rank, Sessions: 252},
		Chart: chart.Analysis{Regime: regime, Score: 0.75, Support: 39, Resistance: 43, Indicators: chart.Indicators{ATR: new(0.8)}}}
	for _, e := range []time.Time{calendar.Date(2027, 1, 15), calendar.Date(2027, 1, 22), calendar.Date(2027, 2, 19)} {
		years := float64(calendar.SessionsBetween(friday, e)) / 252
		for strike := 30.0; strike <= 50; strike++ {
			for _, kind := range []pricing.Kind{pricing.Call, pricing.Put} {
				model := pricing.Option{Kind: kind, Spot: 40, Strike: strike, Years: years, Rate: pricing.ContinuousRate(0.1365)}
				s.Options = append(s.Options, market.OptionQuote{Ticker: "ABCDX", Underlying: "ABCD4", Date: friday, Expiry: e, Kind: kind,
					Strike: strike, Close: model.Price(0.3), Trades: 10, Valuation: &market.Valuation{Volatility: 0.3, Greeks: model.Greeks(0.3)}})
			}
		}
	}
	return s
}

func structures(ideas []strategy.Idea) (names []strategy.Structure) {
	for _, i := range ideas {
		names = append(names, i.Structure)
	}
	return names
}

func TestSuggestFollowsRegimeAndRank(t *testing.T) {
	for _, tt := range []struct {
		regime chart.Regime
		rank   float64
		want   []strategy.Structure
	}{
		// Options are bought only while cheap and sold only while rich.
		// A target two usual days away is in the valley of a Boi, so there is none.
		{chart.Uptrend, 0.1, []strategy.Structure{strategy.BullCallSpread, strategy.RateTrade}},
		// A fair volatility takes the spreads that buy and sell it about alike.
		{chart.BullishReversal, 0.4, []strategy.Structure{strategy.BullCallSpread, strategy.BullPutSpread, strategy.CoveredCall,
			strategy.Collar, strategy.RateTrade}},
		{chart.Uptrend, 0.9, []strategy.Structure{strategy.BullPutSpread, strategy.CoveredCall, strategy.Sigo, strategy.Slide,
			strategy.CoveredStrangle, strategy.BoosterVertical, strategy.BoosterReverse, strategy.LeveragedSeagull,
			strategy.LockedSeagull, strategy.RateTrade}},
		{chart.Downtrend, 0.1, []strategy.Structure{strategy.BearPutSpread, strategy.BrokenWingPut, strategy.LeveragedFence, strategy.Collar}},
		{chart.Downtrend, 0.4, []strategy.Structure{strategy.BearPutSpread, strategy.BearCallSpread, strategy.Collar, strategy.Fence}},
		{chart.BearishReversal, 0.9, []strategy.Structure{strategy.BearCallSpread, strategy.Collar, strategy.Fence}},
		// A call and a put sold alone, too, in a range.
		{chart.Range, 0.9, []strategy.Structure{strategy.ShortStrangle, strategy.ShortStraddle, strategy.IronCondor, strategy.CoveredCall, strategy.EquityButterfly,
			strategy.CoveredStraddle, strategy.Hexabox, strategy.ITMGut, strategy.CoveredGut, strategy.TLAD, strategy.Atlas,
			strategy.RateTrade}},
		// The calendars need the price at a level, which it is not.
		{chart.Range, 0.4, []strategy.Structure{strategy.EquityButterfly, strategy.IronCondor, strategy.CoveredCall,
			strategy.CoveredGut, strategy.RateTrade}},
		{chart.Range, 0.1, []strategy.Structure{strategy.EquityButterfly, strategy.RateTrade}}, // the Copom meets after the expiry
	} {
		ideas := strategy.Suggest(situation(tt.regime, tt.rank))
		if !slices.Equal(structures(ideas), tt.want) {
			t.Errorf("%s at %v: %v, want %v", tt.regime, tt.rank, structures(ideas), tt.want)
		}
		for _, idea := range ideas {
			loss, limited := idea.Legs.MaxLoss() // a Boi loses most at its long strike
			if strategy.SellsAlone(idea.Structure) {
				limited, loss = true, 1 // a call sold alone loses without a limit
			}
			if !limited || loss <= 0 || idea.ProbChart != 0.75 || idea.ProbTheoretical <= 0 || idea.ProbTheoretical >= 1 {
				t.Errorf("%s: loss = %v, idea = %+v", idea.Structure, loss, idea)
			}
			want := calendar.Date(2027, 1, 22) // the one closest to 21 sessions
			if idea.Structure == strategy.BullCallSpread || idea.Structure == strategy.BearPutSpread ||
				idea.Structure == strategy.CallBackspread || idea.Structure == strategy.BrokenWingPut {
				want = calendar.Date(2027, 2, 19) // the first at least 30 sessions away
			}
			if idea.Structure == strategy.LeveragedSeagull || idea.Structure == strategy.LockedSeagull {
				want = idea.Expiry // the expiry whose put pays for the ten spreads
			}
			if !idea.Expiry.Equal(want) {
				t.Errorf("%s: expiry = %s, want %s", idea.Structure, idea.Expiry, want)
			}
		}
	}
}

func TestUnknownVolatilityBuysAndSellsNoOptions(t *testing.T) {
	for regime, want := range map[chart.Regime][]strategy.Structure{
		chart.Uptrend:   {strategy.Collar, strategy.RateTrade},
		chart.Downtrend: {strategy.Collar},
		chart.Range:     {strategy.RateTrade},
	} {
		s := situation(regime, 0.1)
		s.Rank = nil
		if got := structures(strategy.Suggest(s)); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", regime, got, want)
		}
	}
}

func TestStraddleBeforeCopom(t *testing.T) {
	s := situation(chart.Range, 0.1)
	s.Calendar.SessionsToCopom = 10
	ideas := strategy.Suggest(s)
	if len(ideas) != 2 || ideas[0].Structure != strategy.LongStraddle || ideas[0].Legs[0].Strike != ideas[0].Legs[1].Strike ||
		*ideas[0].Levels.TargetUpper <= 40 || ideas[0].Levels.StopLower != nil {
		t.Errorf("ideas = %+v", ideas)
	}
}

func TestLevels(t *testing.T) {
	up := strategy.Suggest(situation(chart.Uptrend, 0.1))[0].Levels
	if up.Entry != 40 || !near(*up.StopLower, 39) || !near(*up.TargetUpper, 42) || up.StopUpper != nil || up.TargetLower != nil {
		t.Errorf("support is closer than two ATR: %+v", up)
	}
	down := strategy.Suggest(situation(chart.Downtrend, 0.1))[0].Levels
	if !near(*down.StopUpper, 41.6) || !near(*down.TargetLower, 36.8) || down.StopLower != nil {
		t.Errorf("two ATR are closer than the resistance: %+v", down)
	}
	condor := strategy.Suggest(situation(chart.Range, 0.9))[0].Levels
	if !(*condor.StopLower < *condor.TargetLower && *condor.TargetLower < 40 && 40 < *condor.TargetUpper && *condor.TargetUpper < *condor.StopUpper) {
		t.Errorf("condor: %+v", condor)
	}
}

func TestSuggestNeedsUsableOptions(t *testing.T) {
	for name, change := range map[string]func(*market.OptionQuote){
		"few trades": func(o *market.OptionQuote) { o.Trades = 4 },
		"no value":   func(o *market.OptionQuote) { o.Valuation = nil },
		"too near":   func(o *market.OptionQuote) { o.Expiry = calendar.Date(2026, 12, 23) },
		"same price": func(o *market.OptionQuote) { o.Close = 1 }, // a spread for nothing
	} {
		s := situation(chart.Uptrend, 0.1)
		for i := range s.Options {
			change(&s.Options[i])
		}
		if ideas := strategy.Suggest(s); len(ideas) != 0 {
			t.Errorf("%s: %+v", name, ideas)
		}
	}
}

func TestBracketAndSeason(t *testing.T) {
	// Cheap needs both below 25% and 30%, rich both at 50% or more.
	for rank, want := range map[[2]float64]strategy.Bracket{
		{0.1, 0.1}: "low", {0.24, 0.29}: "low", {0.25, 0.1}: "middle", {0.1, 0.3}: "middle",
		{0.5, 0.5}: "high", {1, 1}: "high", {0.6, 0.49}: "middle", {0.49, 0.9}: "middle",
	} {
		if got := strategy.BracketOf(&pricing.VolatilityRank{Value: rank[0], Percentile: rank[1]}, strategy.DefaultRules); got != want {
			t.Errorf("%v: %s, want %s", rank, got, want)
		}
	}
	if strategy.BracketOf(nil, strategy.DefaultRules) != strategy.Unknown {
		t.Error("no rank has no bracket")
	}
	for date, want := range map[[3]int]strategy.Season{{2026, 12, 18}: "year_end", {2027, 2, 5}: "carnival", {2027, 3, 12}: "copom_week",
		{2027, 5, 18}: "expiry_week", {2027, 5, 4}: "ordinary"} {
		if got := strategy.SeasonOf(calendar.ContextOf(calendar.Date(date[0], time.Month(date[1]), date[2]))); got != want {
			t.Errorf("%v: %s, want %s", date, got, want)
		}
	}
}

func TestQuantities(t *testing.T) {
	call := func(side strategy.Side, strike, price float64, quantity int) strategy.Leg {
		return strategy.Leg{Side: side, Instrument: strategy.Call, Ticker: "C" + string(side), Strike: strike, Price: price, Quantity: quantity}
	}
	// Two calls bought for each one sold: the profit keeps growing above 44.
	ratio := strategy.Position{call(strategy.Buy, 40, 2, 200), call(strategy.Sell, 44, 0.5, 100)}
	if !near(ratio.Cost(), 350) {
		t.Errorf("cost = %v, want 350", ratio.Cost())
	}
	if _, limited := ratio.MaxProfit(); limited {
		t.Error("the profit should have no limit")
	}
	if loss, limited := ratio.MaxLoss(); !limited || !near(loss, 350) {
		t.Errorf("max loss = %v, %v, want 350", loss, limited)
	}
	if got := ratio.Breakevens(); !slices.EqualFunc(got, []float64{41.75}, near) {
		t.Errorf("break-evens = %v, want 41.75", got)
	}
	if !near(ratio.ProfitAt(46), 200*6-100*2-350) {
		t.Errorf("profit at 46 = %v", ratio.ProfitAt(46))
	}
}

func TestPositionGreeks(t *testing.T) {
	position := strategy.Position{
		{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "PETRA40", Strike: 40, Price: 2, Quantity: 200},
		{Side: strategy.Sell, Instrument: strategy.Put, Ticker: "PETRM38", Strike: 38, Price: 1, Quantity: 100},
		{Side: strategy.Buy, Instrument: strategy.Stock, Ticker: "PETR4", Price: 40, Quantity: 100},
	}
	valuations := map[string]pricing.Greeks{
		"PETRA40": {Delta: 0.5, Gamma: 0.1, Theta: -0.02, Vega: 0.05},
		"PETRM38": {Delta: -0.4, Gamma: 0.1, Theta: -0.01, Vega: 0.05},
	}
	got, ok := position.Greeks(valuations)
	want := pricing.Greeks{Delta: 240, Gamma: 10, Theta: -3, Vega: 5}
	if !ok || !near(got.Delta, want.Delta) || !near(got.Gamma, want.Gamma) || !near(got.Theta, want.Theta) || !near(got.Vega, want.Vega) {
		t.Errorf("greeks = %+v, %v, want %+v", got, ok, want)
	}
	delete(valuations, "PETRM38")
	if _, ok := position.Greeks(valuations); ok {
		t.Error("an option without a valuation should leave the Greeks unknown")
	}
}

// A stop inside an ordinary session would be hit by noise.
func TestStopsAreAtLeastAUsualSessionAway(t *testing.T) {
	for _, regime := range []chart.Regime{chart.Uptrend, chart.Downtrend} {
		s := situation(regime, 0.1)
		s.Chart.Support, s.Chart.Resistance = 39.9, 40.1
		l := strategy.Suggest(s)[0].Levels
		stop, target := l.StopLower, l.TargetUpper
		if regime == chart.Downtrend {
			stop, target = l.StopUpper, l.TargetLower
		}
		if !near(math.Abs(*stop-40), 0.8) || !near(math.Abs(*target-40), 1.6) {
			t.Errorf("%s: stop %v, target %v", regime, *stop, *target)
		}
	}
}

// TestSuggestTriesTheNextExpiries: a structure that cannot be built on the
// expiry closest to 21 sessions is built on the next closest.
func TestSuggestTriesTheNextExpiries(t *testing.T) {
	s := situation(chart.Uptrend, 0.9)
	usual := calendar.Date(2027, 1, 22)
	kept := s.Options[:0]
	for _, o := range s.Options {
		if !(o.Expiry.Equal(usual) && o.Kind == pricing.Put) {
			kept = append(kept, o)
		}
	}
	s.Options = kept
	idea := find(t, strategy.Suggest(s), strategy.BullPutSpread)
	if idea.Expiry.Equal(usual) {
		t.Errorf("expiry = %s", idea.Expiry)
	}
	// The covered call still takes the usual expiry, which has its calls.
	if idea := find(t, strategy.Suggest(s), strategy.CoveredCall); !idea.Expiry.Equal(usual) {
		t.Errorf("covered call expiry = %s", idea.Expiry)
	}
}

// TestConsiderTellsWhyAStructureWasLeftOut, so that the limits can be tuned.
func TestConsiderTellsWhyAStructureWasLeftOut(t *testing.T) {
	ideas, rejected := strategy.Consider(situation(chart.Range, 0.4))
	if len(ideas) != 5 || !slices.Contains(rejected, strategy.Rejection{Structure: strategy.TimeSlide, Reason: strategy.NotAtLevel}) {
		t.Errorf("ideas %v, rejected %+v", structures(ideas), rejected)
	}
	s := situation(chart.Uptrend, 0.4)
	for i := range s.Options {
		s.Options[i].Trades = 1
	}
	ideas, rejected = strategy.Consider(s)
	if len(ideas) != 0 || len(rejected) != 1 || rejected[0].Reason != strategy.NoExpiry {
		t.Errorf("without traded options: ideas %v, rejected %+v", structures(ideas), rejected)
	}
	s = situation(chart.Uptrend, 0.4)
	kept := s.Options[:0]
	for _, o := range s.Options {
		if o.Kind == pricing.Call {
			kept = append(kept, o)
		}
	}
	s.Options = kept
	_, rejected = strategy.Consider(s)
	if !slices.Contains(rejected, strategy.Rejection{Structure: strategy.BullPutSpread, Reason: strategy.NoStrikes}) {
		t.Errorf("without puts: %+v", rejected)
	}
}

// richer prices the puts of an expiry, or one strike of it, at a higher
// volatility than the share's, as when demand for protection lifts them.
func richer(s strategy.Situation, expiry time.Time, strike, volatility float64) strategy.Situation {
	for i, o := range s.Options {
		if o.Kind != pricing.Put || !o.Expiry.Equal(expiry) || strike > 0 && o.Strike != strike {
			continue
		}
		model := pricing.Option{Kind: pricing.Put, Spot: 40, Strike: o.Strike, Years: float64(calendar.SessionsBetween(friday, expiry)) / 252,
			Rate: pricing.ContinuousRate(0.1365)}
		s.Options[i].Close = model.Price(volatility)
		s.Options[i].Valuation = &market.Valuation{Volatility: volatility, Greeks: model.Greeks(volatility)}
	}
	return s
}

// TestCreditSpreadSellsTheRichestOption: of every pair of strikes, the spread
// sells the put whose skew prices it above the volatility of the share, not
// the one nearest a fixed delta.
func TestCreditSpreadSellsTheRichestOption(t *testing.T) {
	usual := calendar.Date(2027, 1, 22)
	plain := find(t, strategy.Suggest(situation(chart.Uptrend, 0.9)), strategy.BullPutSpread)
	idea := find(t, strategy.Suggest(richer(situation(chart.Uptrend, 0.9), usual, 38, 0.33)), strategy.BullPutSpread)
	if plain.Legs[0].Strike == 38 || idea.Legs[0].Strike != 38 || !idea.Expiry.Equal(usual) {
		t.Errorf("sold %v on %s, without the rich put %v", idea.Legs[0].Strike, idea.Expiry, plain.Legs[0].Strike)
	}
}

// TestSuggestTakesTheNextMonthWhenClearlyBetter: the expiry closest to 21
// sessions is kept unless another one scores clearly better.
func TestSuggestTakesTheNextMonthWhenClearlyBetter(t *testing.T) {
	next := calendar.Date(2027, 2, 19)
	idea := find(t, strategy.Suggest(richer(situation(chart.Uptrend, 0.9), next, 0, 0.45)), strategy.BullPutSpread)
	if !idea.Expiry.Equal(next) {
		t.Errorf("expiry = %s, want the next month", idea.Expiry)
	}
}

// TestARangeTradesItsEdges: in a range the price turns at its levels, so at
// the support a bullish credit spread is added and at the resistance a
// bearish one, while options are fair or rich. Buying a spread still needs a
// setup as its trigger.
func TestARangeTradesItsEdges(t *testing.T) {
	for _, tt := range []struct {
		rank      float64
		bearish   bool
		want, not []strategy.Structure
	}{
		{0.4, false, []strategy.Structure{strategy.BullPutSpread}, []strategy.Structure{strategy.BullCallSpread, strategy.BearCallSpread}},
		{0.4, true, []strategy.Structure{strategy.BearCallSpread}, []strategy.Structure{strategy.BearPutSpread, strategy.BullPutSpread}},
		{0.9, false, []strategy.Structure{strategy.BullPutSpread}, []strategy.Structure{strategy.BullCallSpread}},
		{0.1, true, nil, []strategy.Structure{strategy.BearPutSpread, strategy.BearCallSpread}},
	} {
		s := situation(chart.Range, tt.rank)
		if tt.bearish {
			s.Chart.Resistance = s.Spot + 0.5
		} else {
			s.Chart.Support = s.Spot - 0.5
		}
		got := structures(strategy.Suggest(s))
		for _, w := range tt.want {
			if !slices.Contains(got, w) {
				t.Errorf("rank %v, bearish %v: no %s in %v", tt.rank, tt.bearish, w, got)
			}
		}
		for _, n := range tt.not {
			if slices.Contains(got, n) {
				t.Errorf("rank %v, bearish %v: %s in %v", tt.rank, tt.bearish, n, got)
			}
		}
	}
}

// TestCreditSpreadIgnoresAStaleClose: a close far from its neighbours, as
// when an option last traded long before the others, is not an edge.
func TestCreditSpreadIgnoresAStaleClose(t *testing.T) {
	usual := calendar.Date(2027, 1, 22)
	s := situation(chart.Uptrend, 0.9)
	for i, o := range s.Options {
		if o.Kind == pricing.Put && o.Expiry.Equal(usual) && o.Strike == 38 {
			// Twice the price of the model, without the volatility to match:
			// the close of another hour.
			s.Options[i].Close *= 2
		}
	}
	idea := find(t, strategy.Suggest(s), strategy.BullPutSpread)
	for _, l := range idea.Legs {
		if l.Strike == 38 && idea.Expiry.Equal(usual) {
			t.Errorf("sold the stale close: %+v", idea.Legs)
		}
	}
}
