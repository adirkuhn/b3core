package realtime_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/realtime"
)

func TestTheMidOfProfitIsValuedAtTheLiveSpot(t *testing.T) {
	now := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	expiry := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	option := market.OptionQuote{Ticker: "PETRA41", Kind: pricing.Call, Strike: 41, Expiry: expiry, Close: 1.5, Spot: 40}
	quote := realtime.Quote{Ticker: "PETRA41", Bid: new(1.9), Ask: new(2.1), QuotedAt: now}
	got, ok := realtime.Value(option, quote, 41.5, 0.15, now)
	if !ok || got.Mid != 2 {
		t.Fatalf("Value() = %+v, %v", got, ok)
	}
	years := float64(calendar.SessionsBetween(calendar.Today(now), expiry)) / pricing.SessionsPerYear
	model := pricing.Option{Kind: pricing.Call, Spot: 41.5, Strike: 41, Years: years, Rate: pricing.ContinuousRate(0.15)}
	if price := model.Price(got.Volatility); math.Abs(price-2) > 1e-6 {
		t.Errorf("the volatility explains %.6f, not the mid", price)
	}
	if want := model.Greeks(got.Volatility).Delta; math.Abs(got.Greeks.Delta-want) > 1e-9 || got.Greeks.Delta <= 0.5 {
		t.Errorf("delta = %v, want %v", got.Greeks.Delta, want)
	}
}

func TestOneSideOrAStaleQuoteIsNotValued(t *testing.T) {
	now := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	option := market.OptionQuote{Kind: pricing.Put, Strike: 41, Expiry: time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)}
	traded := now.Add(-time.Hour)
	// The last of today stands in for a missing side.
	if got, ok := realtime.Value(option, realtime.Quote{Bid: new(1.0), Last: new(1.2), TradedAt: &traded, QuotedAt: now}, 41, 0.15, now); !ok || got.Mid != 1.2 {
		t.Errorf("one side with a trade of today = %+v, %v", got, ok)
	}
	if _, ok := realtime.Value(option, realtime.Quote{Bid: new(1.0), QuotedAt: now}, 41, 0.15, now); ok {
		t.Error("one side alone is valued")
	}
	if _, ok := realtime.Value(option, realtime.Quote{Bid: new(1.0), Ask: new(1.1), QuotedAt: now.Add(-time.Hour)}, 41, 0.15, now); ok {
		t.Error("a stale quote is valued")
	}
	// A price no volatility explains, below the intrinsic value.
	if _, ok := realtime.Value(option, realtime.Quote{Bid: new(0.01), Ask: new(0.02), QuotedAt: now}, 30, 0.15, now); ok {
		t.Error("a price below the intrinsic value is valued")
	}
}
