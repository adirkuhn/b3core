package strategy_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

type deepCalls struct{ marketData }

func (d *deepCalls) OptionsOn(ctx context.Context, ticker string, date time.Time) ([]market.OptionQuote, error) {
	if ctx.Value(inTenant{}) == nil {
		return nil, errors.New("options are read in a tenant transaction")
	}
	jan, feb := calendar.Date(2027, 1, 15), calendar.Date(2027, 2, 19)
	return []market.OptionQuote{
		{Ticker: "ABCDA30", Expiry: jan, Kind: pricing.Call, Strike: 30, Close: 10.5, Volume: 1e4},
		{Ticker: "ABCDA35", Expiry: jan, Kind: pricing.Call, Strike: 35, Close: 5.2, Volume: 9e5},
		{Ticker: "ABCDB32", Expiry: feb, Kind: pricing.Call, Strike: 32, Close: 8.9, Volume: 5e5},
	}, nil
}

func TestRateTradesAreSortedAndFiltered(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	uc := appstrategy.NewRateTrades(&transactor{}, analyser{}, &deepCalls{}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{})
	got, err := uc.Execute(context.Background(), appstrategy.RateTradesInput{User: user, Ticker: "ABCD4"})
	if err != nil || got.Spot != 40 || !got.Date.Equal(session) || got.Selic != 0.15 || len(got.Candidates) != 3 {
		t.Fatalf("rate trades = %+v, %v", got, err)
	}
	// By the yield per year first.
	for i := 1; i < len(got.Candidates); i++ {
		if *got.Candidates[i-1].Returns.PerYear < *got.Candidates[i].Returns.PerYear {
			t.Errorf("not by the yield per year: %v", got.Candidates)
		}
	}
	tickers := func(in appstrategy.RateTradesInput) []string {
		in.User, in.Ticker = user, "ABCD4"
		r, err := uc.Execute(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range r.Candidates {
			out = append(out, c.Option.Ticker)
		}
		return out
	}
	if got := tickers(appstrategy.RateTradesInput{Sort: appstrategy.ByProtection}); got[0] != "ABCDA30" {
		t.Errorf("by protection = %v", got)
	}
	if got := tickers(appstrategy.RateTradesInput{Sort: appstrategy.ByLiquidity}); got[0] != "ABCDA35" {
		t.Errorf("by liquidity = %v", got)
	}
	feb := calendar.Date(2027, 2, 19)
	if got := tickers(appstrategy.RateTradesInput{Expiry: &feb}); len(got) != 1 || got[0] != "ABCDB32" {
		t.Errorf("of february = %v", got)
	}
	// ABCDA30 earns 0.5 on 29.5, 1.7%; ABCDA35 0.2 on 34.8, 0.6%.
	if got := tickers(appstrategy.RateTradesInput{MinReturn: new(0.01)}); len(got) != 2 || got[0] == "ABCDA35" || got[1] == "ABCDA35" {
		t.Errorf("at least 1%% = %v", got)
	}
	if _, err := appstrategy.NewRateTrades(&transactor{}, analyser{outdated: true}, &deepCalls{}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{}).
		Execute(context.Background(), appstrategy.RateTradesInput{User: user, Ticker: "ABCD4"}); !errors.Is(err, market.ErrOutdatedPrices) {
		t.Errorf("outdated: %v", err)
	}
}
