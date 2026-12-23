package strategy_test

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// pastPrices serves three sessions of the asset and of the two calls of
// marketData.
type pastPrices struct {
	marketData
	expiry  time.Time
	tickers []string
}

func (p *pastPrices) Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error) {
	if ctx.Value(inTenant{}) == nil {
		return nil, errors.New("bars are read in a tenant transaction")
	}
	var bars []market.AssetBar
	for i, close := range []float64{39, 40, 41} {
		bars = append(bars, market.AssetBar{Asset: market.Asset{Ticker: ticker},
			Bar: chart.Bar{Date: calendar.Date(2026, 12, 16+i), Close: close}})
	}
	return bars, nil
}

func (p *pastPrices) OptionCloses(ctx context.Context, expiry time.Time, tickers []string, from time.Time) ([]strategy.LegClose, error) {
	p.mu.Lock()
	p.expiry, p.tickers = expiry, tickers
	p.mu.Unlock()
	d := func(day int) time.Time { return calendar.Date(2026, 12, day) }
	return []strategy.LegClose{
		{Ticker: "ABCDA40", Date: d(16), Close: 1.5}, {Ticker: "ABCDA40", Date: d(17), Close: 1.8},
		{Ticker: "ABCDA44", Date: d(17), Close: 0.4}, {Ticker: "ABCDA40", Date: d(18), Close: 2},
		{Ticker: "ABCDA44", Date: d(18), Close: 0.5},
	}, nil
}

func TestSymbolHistory(t *testing.T) {
	data, tx := &pastPrices{}, &transactor{}
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	orders := []strategy.Order{{Side: strategy.Buy, Ticker: "ABCDA40", Quantity: 300}, {Side: strategy.Sell, Ticker: "ABCDA44", Quantity: 300}}
	got, err := appstrategy.NewSymbolHistory(tx, analyser{}, data, clock{}).Execute(context.Background(),
		appstrategy.EvaluateInput{User: user, Ticker: "ABCD4", Orders: orders})
	if err != nil {
		t.Fatal(err)
	}
	if !data.expiry.Equal(calendar.Date(2027, 1, 15)) || !slices.Equal(data.tickers, []string{"ABCDA40", "ABCDA44"}) || tx.tenants[0] != user.TenantID {
		t.Errorf("asked for %v of %s", data.tickers, data.expiry)
	}
	// Per unit of the structure, from the first session with both calls.
	want := []float64{1.8 - 0.4, 2 - 0.5}
	if got.Ticker != "ABCD4" || got.Units != 300 || len(got.Points) != 2 || !got.Points[0].Date.Equal(calendar.Date(2026, 12, 17)) {
		t.Fatalf("symbol = %+v", got)
	}
	for i, p := range got.Points {
		if math.Abs(p.Value-want[i]) > 1e-9 {
			t.Errorf("%d: %v, want %v", i, p.Value, want[i])
		}
	}
}
