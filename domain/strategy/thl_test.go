package strategy_test

import (
	"slices"
	"testing"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

var june = calendar.Date(2027, 6, 18)

// withLong adds calls about six months away, the long leg of a THL.
func withLong(s strategy.Situation) strategy.Situation {
	years := float64(calendar.SessionsBetween(friday, june)) / 252
	for strike := 30.0; strike <= 50; strike++ {
		model := pricing.Option{Kind: pricing.Call, Spot: 40, Strike: strike, Years: years, Rate: pricing.ContinuousRate(0.1365)}
		s.Options = append(s.Options, market.OptionQuote{Ticker: "ABCDF", Underlying: "ABCD4", Date: friday, Expiry: june, Kind: pricing.Call,
			Strike: strike, Close: model.Price(0.3), Trades: 10, Valuation: &market.Valuation{Volatility: 0.3, Greeks: model.Greeks(0.3)}})
	}
	return s
}

// pairs tells that every call sold near is covered by a long call at its strike.
func covered(t *testing.T, idea strategy.Idea) (strikes []float64) {
	t.Helper()
	for _, l := range idea.Legs {
		if l.Instrument != strategy.Call || l.Side != strategy.Sell {
			continue
		}
		long := slices.IndexFunc(idea.Legs, func(o strategy.Leg) bool {
			return o.Side == strategy.Buy && o.Instrument == strategy.Call && o.Strike == l.Strike && o.Later != nil && o.Later.Expiry.Equal(june)
		})
		if l.Later != nil || long < 0 {
			t.Fatalf("%s: call sold at %v without its long call: %+v", idea.Structure, l.Strike, idea.Legs)
		}
		strikes = append(strikes, l.Strike)
	}
	return strikes
}

// TestTHL sells the call of the month against a call about six months away
// at the same strike, rolled each month while the price stays in the band.
func TestTHL(t *testing.T) {
	s := situation(chart.Range, 0.4)
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.THL) {
		t.Errorf("a THL without a long expiry: %v", got)
	}
	ideas := strategy.Suggest(withLong(s))
	thl := find(t, ideas, strategy.THL)
	if strikes := covered(t, thl); len(thl.Legs) != 2 || len(strikes) != 1 || strikes[0] != 40 {
		t.Errorf("legs = %+v", thl.Legs)
	}
	if !thl.Plan.Roll || !thl.Plan.ExitBy.Before(thl.Expiry) {
		t.Errorf("plan = %+v", thl.Plan)
	}
	// The band is two standard deviations of the month around the price.
	if l := thl.Levels; l.TargetLower == nil || l.TargetUpper == nil || *l.TargetLower >= 38 || *l.TargetUpper <= 42 || *l.TargetLower < 33 {
		t.Errorf("levels = %+v", l)
	}
	mesh := find(t, ideas, strategy.THLMesh)
	strikes := covered(t, mesh)
	if len(mesh.Legs) != 6 || len(strikes) != 3 || !(strikes[0] < 40 && strikes[1] == 40 && strikes[2] > 40) {
		t.Errorf("mesh legs = %+v", mesh.Legs)
	}
	// Each THL of the mesh earns most near its strike, so the mesh earns
	// over a wider range of prices than a single THL.
	if single, wide := profitable(thl.Legs), profitable(mesh.Legs); single <= 0 || wide <= single*1.2 {
		t.Errorf("profitable over %v, the mesh over %v", single, wide)
	}
}

// TestFinancedTHL sells a put and a call of the month to pay for the long
// call: at the money (straddle) or apart (strangle), in an uptrend.
func TestFinancedTHL(t *testing.T) {
	ideas := strategy.Suggest(withLong(situation(chart.Uptrend, 0.9)))
	straddle := find(t, ideas, strategy.THLStraddle)
	call := covered(t, straddle)
	put := slices.IndexFunc(straddle.Legs, func(l strategy.Leg) bool { return l.Instrument == strategy.Put && l.Side == strategy.Sell })
	if len(straddle.Legs) != 3 || len(call) != 1 || put < 0 || straddle.Legs[put].Strike != call[0] {
		t.Errorf("straddle legs = %+v", straddle.Legs)
	}
	// The options sold pay for part of the long call.
	plain := find(t, strategy.Suggest(withLong(situation(chart.Range, 0.9))), strategy.THL)
	if straddle.Legs.Cost() >= plain.Legs.Cost() || straddle.Legs.Cost() <= 0 {
		t.Errorf("cost %v, a plain THL %v", straddle.Legs.Cost(), plain.Legs.Cost())
	}
	strangle := find(t, ideas, strategy.THLStrangle)
	call = covered(t, strangle)
	put = slices.IndexFunc(strangle.Legs, func(l strategy.Leg) bool { return l.Instrument == strategy.Put && l.Side == strategy.Sell })
	if len(strangle.Legs) != 3 || put < 0 || !(strangle.Legs[put].Strike < 40 && call[0] > 40) || !strangle.Plan.Roll {
		t.Errorf("strangle legs = %+v", strangle.Legs)
	}
}

// profitable is how wide the range of prices is where a position earns at the
// near expiry.
func profitable(p strategy.Position) (width float64) {
	for price := 30.0; price <= 50; price += 0.05 {
		if p.ProfitAt(price) > 0 {
			width += 0.05
		}
	}
	return width
}
