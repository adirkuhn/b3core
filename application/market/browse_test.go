package market_test

import (
	"context"
	"testing"
	"time"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
)

// barsReader answers only what Browse.Bars asks.
type barsReader struct {
	market.Reader
	limit int
}

func (r *barsReader) Asset(context.Context, string) (market.AssetBar, error) {
	return market.AssetBar{}, nil
}
func (r *barsReader) Bars(_ context.Context, _ string, _ time.Time, limit int) ([]market.AssetBar, error) {
	r.limit = limit
	day := func(d int, c float64) market.AssetBar {
		return market.AssetBar{Bar: chart.Bar{Date: time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC), Open: c, High: c, Low: c, Close: c}}
	}
	return []market.AssetBar{day(14, 10), day(16, 11), day(21, 12)}, nil
}

func TestBarsJoinWeeksAfterReadingSessions(t *testing.T) {
	reader := &barsReader{}
	browse := app.NewBrowse(&world{}, reader)
	weeks, err := browse.Bars(context.Background(), "ABCD3", time.Now(), 250, chart.Weekly)
	if err != nil || len(weeks) != 2 || weeks[0].Close != 11 || reader.limit != 250 {
		t.Errorf("weeks = %+v, limit = %d, err = %v", weeks, reader.limit, err)
	}
}
