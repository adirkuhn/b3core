package market_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

func TestValue(t *testing.T) {
	today := calendar.Date(2026, 12, 18)
	soon, month, far := calendar.Date(2026, 12, 23), calendar.Date(2027, 1, 15), calendar.Date(2027, 6, 18)
	option := func(ticker string, kind pricing.Kind, strike float64, expiry time.Time, sigma float64) market.OptionQuote {
		model := pricing.Option{Kind: kind, Spot: 40, Strike: strike, Rate: pricing.ContinuousRate(0.1365),
			Years: float64(calendar.SessionsBetween(today, expiry)) / 252}
		return market.OptionQuote{Ticker: ticker, Expiry: expiry, UnderlyingISIN: "PETR", Kind: kind, Strike: strike, Close: model.Price(sigma)}
	}
	orphan, broken := option("ORPHAN", pricing.Call, 40, month, 0.3), option("BROKEN", pricing.Call, 20, month, 0.3)
	orphan.UnderlyingISIN = "OTHER"
	broken.Close = 10 // below the intrinsic value
	day := market.Day{
		Date:   today,
		Assets: []market.AssetBar{{Asset: market.Asset{Ticker: "PETR4", ISIN: "PETR"}, Bar: chart.Bar{Close: 40}}, {Asset: market.Asset{Ticker: "VALE3", ISIN: "VALE"}}},
		Options: []market.OptionQuote{
			orphan, broken,
			option("ATMCALL", pricing.Call, 40.5, month, 0.30), option("ATMPUT", pricing.Put, 39, month, 0.34),
			option("OTMCALL", pricing.Call, 48, month, 0.50), option("SOON", pricing.Call, 40, soon, 0.9), option("FAR", pricing.Call, 40, far, 0.1),
		},
	}
	day.Value(0.1365)

	got := map[string]market.OptionQuote{}
	for _, o := range day.Options {
		got[o.Ticker] = o
	}
	if _, ok := got["ORPHAN"]; ok || len(got) != 6 {
		t.Errorf("options = %v", got)
	}
	if b := got["BROKEN"]; b.Valuation != nil || b.Underlying != "PETR4" {
		t.Errorf("broken = %+v", b)
	}
	c := got["ATMCALL"]
	if c.Underlying != "PETR4" || c.Spot != 40 || c.Valuation == nil || math.Abs(c.Valuation.Volatility-0.30) > 1e-6 || c.Valuation.Delta < 0.4 || c.Valuation.Delta > 0.6 {
		t.Errorf("call = %+v, %+v", c, c.Valuation)
	}
	if v := day.Assets[0].Volatility; v == nil || math.Abs(*v-0.32) > 1e-6 {
		t.Errorf("volatility at the money = %v, want 0.32", v)
	}
	if day.Assets[1].Volatility != nil {
		t.Error("VALE3 has no options")
	}
}

func TestURIs(t *testing.T) {
	if got := market.AssetURI("PETR4"); got != "urn:b3lab:asset:PETR4" {
		t.Error(got)
	}
	if got := market.OptionURI("PETRA380", calendar.Date(2026, 1, 16)); got != "urn:b3lab:option:PETRA380:2026-01-16" {
		t.Error(got)
	}
}

// A stored option keeps only its volatility. Its Greeks must come back as the
// import computed them.
func TestNewValuationRepeatsTheImport(t *testing.T) {
	today, expiry := calendar.Date(2026, 12, 18), calendar.Date(2027, 1, 15)
	for _, kind := range []pricing.Kind{pricing.Call, pricing.Put} {
		model := pricing.Option{Kind: kind, Spot: 40, Strike: 41, Rate: pricing.ContinuousRate(0.1365),
			Years: float64(calendar.SessionsBetween(today, expiry)) / 252}
		day := market.Day{Date: today, Assets: []market.AssetBar{{Asset: market.Asset{Ticker: "PETR4", ISIN: "PETR"}, Bar: chart.Bar{Close: 40}}},
			Options: []market.OptionQuote{{Ticker: "PETRA410", Expiry: expiry, UnderlyingISIN: "PETR", Kind: kind, Strike: 41, Close: model.Price(0.3)}}}
		day.Value(0.1365)
		imported := day.Options[0]
		imported.Date = today

		got := market.NewValuation(imported, imported.Valuation.Volatility, 0.1365)
		if got != *imported.Valuation {
			t.Errorf("%s: NewValuation() = %+v, want %+v", kind, got, *imported.Valuation)
		}
	}
}
