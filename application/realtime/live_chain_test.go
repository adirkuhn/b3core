package realtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

	apprealtime "github.com/adirkuhn/b3core/application/realtime"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/realtime"
)

func (b *board) RateOn(ctx context.Context, date time.Time) (market.Rate, error) {
	b.rateOn = date
	return market.Rate{Date: date, Selic: 0.15}, in(ctx)
}

func liveBoard() *board {
	jan, feb := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC), time.Date(2027, 2, 19, 0, 0, 0, 0, time.UTC)
	fresh := now.Add(-time.Minute)
	return &board{
		expiries: []time.Time{jan, feb},
		chains: map[time.Time][]market.OptionQuote{
			jan: {
				{Ticker: "PETRA41", Kind: pricing.Call, Strike: 41, Expiry: jan, Close: 1.5, Spot: 40},
				{Ticker: "PETRM41", Kind: pricing.Put, Strike: 41, Expiry: jan, Close: 1.4, Spot: 40}, // not sent
			},
			feb: {{Ticker: "PETRB41", Kind: pricing.Call, Strike: 41, Expiry: feb, Close: 2, Spot: 40}},
		},
		latest: map[string]realtime.Quote{
			"PETR4":   {Ticker: "PETR4", Last: new(41.5), QuotedAt: fresh},
			"PETRA41": {Ticker: "PETRA41", Bid: new(1.9), Ask: new(2.1), QuotedAt: fresh},
			"PETRB41": {Ticker: "PETRB41", Bid: new(2.5), Ask: new(2.7), QuotedAt: fresh},
		},
	}
}

func TestTheLiveChainValuesTheOptionsProfitSentAtTheLiveSpot(t *testing.T) {
	b := liveBoard()
	got, err := apprealtime.NewLiveChain(quoteDeps(b)).Execute(t.Context(), user, "PETR4", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Spot != 41.5 || !got.Expiry.Equal(b.expiries[0]) || len(got.Items) != 1 || got.Items[0].Ticker != "PETRA41" ||
		got.Items[0].Mid != 2 || got.Items[0].Greeks.Delta <= 0.5 || !b.rateOn.Equal(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Execute() = %+v, rate of %v", got, b.rateOn)
	}
	feb := b.expiries[1]
	if got, err := apprealtime.NewLiveChain(quoteDeps(b)).Execute(t.Context(), user, "PETR4", &feb); err != nil || got.Items[0].Ticker != "PETRB41" {
		t.Errorf("another expiry = %+v, %v", got, err)
	}
}

func TestTheLiveChainNeedsAShareWithAFreshQuoteAndAnExpiryOfIt(t *testing.T) {
	b := liveBoard()
	uc := apprealtime.NewLiveChain(quoteDeps(b))
	if _, err := uc.Execute(t.Context(), user, "PETRA41", nil); !errors.Is(err, realtime.ErrInvalid) {
		t.Errorf("an option: %v", err)
	}
	other := time.Date(2027, 3, 19, 0, 0, 0, 0, time.UTC)
	if _, err := uc.Execute(t.Context(), user, "PETR4", &other); !errors.Is(err, realtime.ErrInvalid) {
		t.Errorf("an expiry of no option: %v", err)
	}
	delete(b.latest, "PETR4")
	if _, err := uc.Execute(t.Context(), user, "PETR4", nil); !errors.Is(err, realtime.ErrNoLiveQuote) {
		t.Errorf("no quote of the share: %v", err)
	}
}
