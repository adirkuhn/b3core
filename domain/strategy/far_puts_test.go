package strategy_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

func TestFarPutsAreThePutsOfASmallDeltaOfEveryExpiry(t *testing.T) {
	const spot, selic, sigma = 40.0, 0.15, 0.35
	day := calendar.Date(2026, 12, 23)
	jan, mar := calendar.Date(2027, 1, 15), calendar.Date(2027, 3, 19)
	put := func(ticker string, expiry time.Time, strike float64) market.OptionQuote {
		years := float64(calendar.SessionsBetween(day, expiry)) / pricing.SessionsPerYear
		price := pricing.Option{Kind: pricing.Put, Spot: spot, Strike: strike, Years: years, Rate: pricing.ContinuousRate(selic)}.Price(sigma)
		return market.OptionQuote{Ticker: ticker, Expiry: expiry, Kind: pricing.Put, Strike: strike, Close: math.Round(price*100) / 100, Trades: 5, Volume: 1e4}
	}
	options := []market.OptionQuote{
		put("ABCDM400", jan, 40), // at the money: delta near 0.45, left out
		put("ABCDM360", jan, 36), // delta about 0.1
		put("ABCDM340", jan, 34), // delta about 0.02 (or below): left out when below 0.03
		put("ABCDO330", mar, 33), // further out in time: delta about 0.08
		{Ticker: "ABCDA440", Expiry: jan, Kind: pricing.Call, Strike: 44, Close: 0.4},
		{Ticker: "ABCDM300", Expiry: jan, Kind: pricing.Put, Strike: 30, Close: 0}, // no trade
		put("ABCDX350", day, 35), // expires today
	}
	got := strategy.FarPuts(spot, day, options, selic, 0.03, 0.12, strategy.Fees{})
	if len(got) == 0 {
		t.Fatal("no far put")
	}
	for _, p := range got {
		if p.Option.Kind != pricing.Put || p.Delta < 0.03 || p.Delta > 0.12 || !p.Option.Expiry.After(day) {
			t.Errorf("%s: delta %v", p.Option.Ticker, p.Delta)
		}
		if math.Abs(p.Volatility-sigma) > 0.02 {
			t.Errorf("%s: volatility %v", p.Option.Ticker, p.Volatility)
		}
		if p.Exercise <= 0 || p.Exercise > 0.15 {
			t.Errorf("%s: chance of exercise %v", p.Option.Ticker, p.Exercise)
		}
		premium := p.Option.Close
		if math.Abs(p.Breakeven-(p.Option.Strike-premium)) > 1e-9 || math.Abs(p.Distance-(spot-p.Option.Strike)/spot) > 1e-9 {
			t.Errorf("%s: breakeven %v, distance %v", p.Option.Ticker, p.Breakeven, p.Distance)
		}
		// The capital is the strike less the premium: what buying the share at the strike costs.
		if math.Abs(p.Returns.Capital-p.Breakeven) > 1e-9 || math.Abs(p.Returns.Max-premium/p.Breakeven) > 1e-9 {
			t.Errorf("%s: returns %+v", p.Option.Ticker, p.Returns)
		}
		if len(p.Stress) != 3 {
			t.Fatalf("%s: stress %+v", p.Option.Ticker, p.Stress)
		}
		for _, s := range p.Stress {
			want := premium - math.Max(0, p.Option.Strike-spot*(1-s.Fall))
			if math.Abs(s.Profit-want) > 1e-9 {
				t.Errorf("%s: a fall of %v ends at %v, want %v", p.Option.Ticker, s.Fall, s.Profit, want)
			}
		}
	}
	tickers := map[string]bool{}
	for _, p := range got {
		tickers[p.Option.Ticker] = true
	}
	if !tickers["ABCDM360"] || !tickers["ABCDO330"] || tickers["ABCDM400"] || tickers["ABCDX350"] || tickers["ABCDM300"] {
		t.Errorf("listed %v", tickers)
	}
	// A fall of 30% makes a far put lose many times its premium.
	if s := got[0].Stress[2]; s.Fall != 0.3 || s.Profit >= 0 {
		t.Errorf("the worst fall = %+v", s)
	}
}
