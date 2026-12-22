package market_test

import (
	"context"
	"testing"
	"time"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// openOptions holds one call wall and one put wall.
type openOptions struct {
	market.Reader
	asked time.Time
	rate  error
}

var gammaSession = calendar.Date(2026, 12, 18)

func (r *openOptions) Asset(_ context.Context, ticker string) (market.AssetBar, error) {
	return market.AssetBar{Asset: market.Asset{Ticker: ticker}, Bar: chart.Bar{Date: gammaSession, Close: 40}}, nil
}

func (r *openOptions) OptionsOn(_ context.Context, _ string, date time.Time) ([]market.OptionQuote, error) {
	r.asked = date
	option := func(kind pricing.Kind, strike float64, interest int64) market.OptionQuote {
		o := market.OptionQuote{Kind: kind, Strike: strike, Expiry: calendar.Date(2027, 1, 15), Date: date, Spot: 40, OpenInterest: &interest}
		o.Valuation = new(market.NewValuation(o, 0.3, 0.15))
		return o
	}
	return []market.OptionQuote{option(pricing.Call, 44, 4000), option(pricing.Put, 36, 6000), option(pricing.Call, 40, 10)}, nil
}

func (r *openOptions) RateOn(context.Context, time.Time) (market.Rate, error) {
	return market.Rate{Selic: 0.15}, r.rate
}

func TestReadGamma(t *testing.T) {
	reader := &openOptions{}
	got, err := app.NewReadGamma(&world{}, reader, reader).Execute(context.Background(), "ABCD4")
	if err != nil || got.Gamma == nil || got.Gamma.CallWall != 44 || got.Gamma.PutWall != 36 {
		t.Fatalf("gamma = %+v, %v", got, err)
	}
	if !reader.asked.Equal(gammaSession) || got.Spot != 40 || !got.Date.Equal(gammaSession) || got.Ticker != "ABCD4" {
		t.Errorf("read %v: %+v", reader.asked, got)
	}
	// Without a rate the options cannot be valued again at other prices.
	reader.rate = market.ErrNoRate
	if got, err := app.NewReadGamma(&world{}, reader, reader).Execute(context.Background(), "ABCD4"); err != nil || got.Gamma != nil {
		t.Errorf("without a rate: %+v, %v", got, err)
	}
}
