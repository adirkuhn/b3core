package strategy_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

type farPuts struct{ marketData }

func (d *farPuts) OptionsOn(ctx context.Context, ticker string, date time.Time) ([]market.OptionQuote, error) {
	if ctx.Value(inTenant{}) == nil {
		return nil, errors.New("options are read in a tenant transaction")
	}
	put := func(ticker string, expiry time.Time, strike, sigma, volume float64) market.OptionQuote {
		years := float64(calendar.SessionsBetween(date, expiry)) / pricing.SessionsPerYear
		price := pricing.Option{Kind: pricing.Put, Spot: 40, Strike: strike, Years: years, Rate: pricing.ContinuousRate(0.15)}.Price(sigma)
		return market.OptionQuote{Ticker: ticker, Expiry: expiry, Kind: pricing.Put, Strike: strike, Close: math.Round(price*1000) / 1000, Volume: volume}
	}
	jan, mar := calendar.Date(2027, 1, 15), calendar.Date(2027, 3, 19)
	return []market.OptionQuote{
		put("ABCDM360", jan, 36, 0.35, 1e3),
		put("ABCDM350", jan, 35, 0.40, 9e5),
		put("ABCDO330", mar, 33, 0.35, 5e4),
		put("ABCDM400", jan, 40, 0.35, 1e6), // at the money: no far put
	}, nil
}

func TestFarPutsAreSortedAndFiltered(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	uc := appstrategy.NewFarPuts(&transactor{}, analyser{}, &farPuts{}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{})
	got, err := uc.Execute(context.Background(), appstrategy.FarPutsInput{User: user, Ticker: "ABCD4"})
	if err != nil || got.Spot != 40 || !got.Date.Equal(session) || got.Selic != 0.15 || len(got.Candidates) != 3 {
		t.Fatalf("far puts = %+v, %v", got, err)
	}
	// The least likely to be exercised first.
	for i := 1; i < len(got.Candidates); i++ {
		if got.Candidates[i-1].Exercise > got.Candidates[i].Exercise {
			t.Errorf("not by the chance of exercise: %v", got.Candidates)
		}
	}
	tickers := func(in appstrategy.FarPutsInput) []string {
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
	if got := tickers(appstrategy.FarPutsInput{Sort: appstrategy.FarByLiquidity}); got[0] != "ABCDM350" {
		t.Errorf("by liquidity = %v", got)
	}
	if got := tickers(appstrategy.FarPutsInput{Sort: appstrategy.FarByDistance}); got[0] != "ABCDO330" {
		t.Errorf("by distance = %v", got)
	}
	mar := calendar.Date(2027, 3, 19)
	if got := tickers(appstrategy.FarPutsInput{Expiry: &mar}); len(got) != 1 || got[0] != "ABCDO330" {
		t.Errorf("of march = %v", got)
	}
	if got := tickers(appstrategy.FarPutsInput{MinReturn: new(0.5)}); len(got) != 0 {
		t.Errorf("at least 50%% = %v", got)
	}
	if _, err := appstrategy.NewFarPuts(&transactor{}, analyser{outdated: true}, &farPuts{}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{}).
		Execute(context.Background(), appstrategy.FarPutsInput{User: user, Ticker: "ABCD4"}); !errors.Is(err, market.ErrOutdatedPrices) {
		t.Errorf("outdated: %v", err)
	}
}
