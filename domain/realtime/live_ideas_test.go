package realtime_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/strategy"
)

var liveNow = time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)

func TestTheOptionsOfTheEngineTakeTheLiveSpotAndTheMidsOfProfit(t *testing.T) {
	expiry := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	options := []market.OptionQuote{
		{Ticker: "PETRA41", Kind: pricing.Call, Strike: 41, Expiry: expiry, Close: 1.5, Spot: 40,
			Valuation: &market.Valuation{Volatility: 0.3}},
		{Ticker: "PETRM41", Kind: pricing.Put, Strike: 41, Expiry: expiry, Close: 1.4, Spot: 40, Bid: new(1.3)},
	}
	quotes := map[string]realtime.Quote{"PETRA41": {Ticker: "PETRA41", Bid: new(1.9), Ask: new(2.1), QuotedAt: liveNow}}
	got := realtime.LiveOptions(options, quotes, 41.5, 0.15, liveNow)
	if got[0].Spot != 41.5 || got[0].Close != 2 || *got[0].Bid != 1.9 || *got[0].Ask != 2.1 || got[0].Valuation.Volatility == 0.3 {
		t.Errorf("sent = %+v", got[0])
	}
	// One Profit did not send keeps its prices, at the live spot.
	if got[1].Spot != 41.5 || got[1].Close != 1.4 || *got[1].Bid != 1.3 {
		t.Errorf("not sent = %+v", got[1])
	}
	if options[0].Close != 1.5 {
		t.Error("the options given were changed")
	}
}

func TestTheLegsArePricedAtTheBookOfProfitAndTellWhichKeptTheClose(t *testing.T) {
	legs := strategy.Position{
		{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "PETRA41", Price: 2, Quantity: 1},
		{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "PETRA44", Price: 0.8, Quantity: 1},
		{Side: strategy.Sell, Instrument: strategy.Put, Ticker: "PETRM38", Price: 0.5, Quantity: 1},
		{Side: strategy.Buy, Instrument: strategy.Stock, Ticker: "PETR4", Price: 40, Quantity: 1},
	}
	quotes := map[string]realtime.Quote{
		"PETRA41": {Ticker: "PETRA41", Bid: new(1.9), Ask: new(2.1), QuotedAt: liveNow},
		"PETRA44": {Ticker: "PETRA44", Bid: new(0.75), Ask: new(0.85), QuotedAt: liveNow},
	}
	got, priced := realtime.Reprice(legs, quotes, 41.5, liveNow)
	if got[0].Price != 2.1 || got[1].Price != 0.75 || got[2].Price != 0.5 || got[3].Price != 41.5 {
		t.Errorf("prices = %v %v %v %v", got[0].Price, got[1].Price, got[2].Price, got[3].Price)
	}
	if !priced[0].Live || !priced[1].Live || priced[2].Live || !priced[3].Live || !priced[0].QuotedAt.Equal(liveNow) {
		t.Errorf("priced = %+v", priced)
	}
	if legs[0].Price != 2 {
		t.Error("the legs given were changed")
	}
}

func TestALegKeptAtTheCloseTellsWhy(t *testing.T) {
	legs := strategy.Position{
		{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "PETRA41", Price: 2, Quantity: 1},
		{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "PETRA44", Price: 0.8, Quantity: 1},
		{Side: strategy.Sell, Instrument: strategy.Put, Ticker: "PETRM38", Price: 0.5, Quantity: 1},
		{Side: strategy.Sell, Instrument: strategy.Put, Ticker: "PETRM36", Price: 0.3, Quantity: 1},
		{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "PETRA42", Price: 1.5, Quantity: 1},
	}
	quotes := map[string]realtime.Quote{
		"PETRA44": {Ticker: "PETRA44", QuotedAt: liveNow.Add(-time.Hour), Ask: new(0.85)},
		"PETRM38": {Ticker: "PETRM38", QuotedAt: liveNow, Ask: new(0.6)},
		"PETRM36": {Ticker: "PETRM36", QuotedAt: liveNow, Bid: new(0.25)},
		"PETRA42": {Ticker: "PETRA42", QuotedAt: liveNow, Bid: new(1.4)},
	}
	_, priced := realtime.Reprice(legs, quotes, 41.5, liveNow)
	want := []realtime.KeptReason{realtime.NotFollowed, realtime.Stale, realtime.NoBid, "", realtime.NoAsk}
	for i, w := range want {
		if priced[i].Kept != w {
			t.Errorf("%s kept %q, want %q", priced[i].Ticker, priced[i].Kept, w)
		}
	}
}
