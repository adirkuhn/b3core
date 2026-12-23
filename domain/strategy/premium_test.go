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

// february is about 45 days after the fixture's Friday.
var february = calendar.Date(2027, 2, 5)

// withFebruary adds an expiry about 45 days away.
func withFebruary(s strategy.Situation) strategy.Situation {
	years := float64(calendar.SessionsBetween(friday, february)) / 252
	for strike := 30.0; strike <= 50; strike++ {
		for _, kind := range []pricing.Kind{pricing.Call, pricing.Put} {
			model := pricing.Option{Kind: kind, Spot: 40, Strike: strike, Years: years, Rate: pricing.ContinuousRate(0.1365)}
			s.Options = append(s.Options, market.OptionQuote{Ticker: "ABCDN", Underlying: "ABCD4", Date: friday, Expiry: february, Kind: kind,
				Strike: strike, Close: model.Price(0.3), Trades: 10, Valuation: &market.Valuation{Volatility: 0.3, Greeks: model.Greeks(0.3)}})
		}
	}
	return s
}

// premiumOn turns the premium structures on, as an admin would.
func premiumOn(s strategy.Situation) strategy.Situation {
	s.Rules.Premium = true
	return s
}

func TestPremiumStructuresAreOffByDefault(t *testing.T) {
	s := withFebruary(situation(chart.Range, 0.4))
	s.Quality = quality(6, 6)
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.ShortPut) || strategy.DefaultRules.Premium {
		t.Errorf("on by default: %v", got)
	}
}

func quality(score, applicable int) *strategy.Quality {
	return &strategy.Quality{Score: score, Applicable: applicable}
}

// TestShortPutOnAGoodCompany sells a put of delta 0.16 about 45 days away,
// left 21 days before the expiry or once 65% of the credit is earned.
func TestShortPutOnAGoodCompany(t *testing.T) {
	s := premiumOn(withFebruary(situation(chart.Range, 0.4)))
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.ShortPut) {
		t.Errorf("a put without the quality of the company: %v", got)
	}
	s.Quality = quality(5, 6)
	idea := find(t, strategy.Suggest(s), strategy.ShortPut)
	put := idea.Legs[0]
	if len(idea.Legs) != 1 || put.Side != strategy.Sell || put.Instrument != strategy.Put || !idea.Expiry.Equal(february) {
		t.Fatalf("idea = %+v", idea)
	}
	for _, o := range s.Options {
		if o.Kind == pricing.Put && o.Expiry.Equal(february) && o.Strike == put.Strike && math.Abs(math.Abs(o.Valuation.Delta)-0.16) > 0.05 {
			t.Errorf("delta %v", o.Valuation.Delta)
		}
	}
	p := idea.Plan
	if p.BuyBack == nil || !near(*p.BuyBack, 0.35*put.Price) {
		t.Errorf("buy back at %v, credit %v", p.BuyBack, put.Price)
	}
	// The last session at least 21 days before the expiry.
	if latest := february.AddDate(0, 0, -21); p.ExitBy.After(latest) || !calendar.NextSession(p.ExitBy).After(latest) {
		t.Errorf("exit by %s", p.ExitBy.Format(time.DateOnly))
	}
	// The capital is the cash to buy the share at the strike, less the credit.
	if idea.Returns == nil || !near(idea.Returns.Capital, put.Strike-put.Price) {
		t.Errorf("returns %+v", idea.Returns)
	}
	// Not in a fall, not on an ordinary company, not while options are cheap.
	for _, other := range []strategy.Situation{
		premiumOn(withFebruary(situation(chart.Downtrend, 0.4))), premiumOn(withFebruary(situation(chart.Range, 0.1))),
	} {
		other.Quality = quality(5, 6)
		if got := structures(strategy.Suggest(other)); slices.Contains(got, strategy.ShortPut) {
			t.Errorf("%s at %v: %v", other.Chart.Regime, other.Rank.Value, got)
		}
	}
	s.Quality = quality(3, 6)
	if got := structures(strategy.Suggest(s)); slices.Contains(got, strategy.ShortPut) {
		t.Errorf("an ordinary company: %v", got)
	}
}

// TestShortCallOnABadCompany sells a call of delta 0.16, with a call further
// out bought so that the loss has a limit.
func TestShortCallOnABadCompany(t *testing.T) {
	s := premiumOn(withFebruary(situation(chart.Range, 0.9)))
	s.Quality = quality(1, 6)
	got := strategy.Suggest(s)
	if slices.Contains(structures(got), strategy.ShortPut) {
		t.Errorf("a put on a bad company: %v", structures(got))
	}
	idea := find(t, got, strategy.ProtectedShortCall)
	sold, bought := idea.Legs[0], idea.Legs[1]
	if sold.Side != strategy.Sell || bought.Side != strategy.Buy || sold.Instrument != strategy.Call || bought.Strike <= sold.Strike ||
		!idea.Expiry.Equal(february) || idea.Plan.BuyBack == nil || !near(*idea.Plan.BuyBack, 0.35*(sold.Price-bought.Price)) {
		t.Errorf("idea = %+v", idea)
	}
	up := premiumOn(withFebruary(situation(chart.Uptrend, 0.9)))
	up.Quality = s.Quality
	if slices.Contains(structures(strategy.Suggest(up)), strategy.ProtectedShortCall) {
		t.Error("a call sold in an uptrend")
	}
}
