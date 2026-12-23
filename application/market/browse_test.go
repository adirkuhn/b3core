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
	weeks, err := browse.Bars(context.Background(), "ABCD3", time.Now(), 250, chart.Weekly, false)
	if err != nil || len(weeks) != 2 || weeks[0].Close != 11 || reader.limit != 250 {
		t.Errorf("weeks = %+v, limit = %d, err = %v", weeks, reader.limit, err)
	}
}

type splitReader struct{ barsReader }

func (r *splitReader) Bars(context.Context, string, time.Time, int) ([]market.AssetBar, error) {
	day := func(d int, open, close float64, distribution int) market.AssetBar {
		return market.AssetBar{Bar: chart.Bar{Date: time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC), Open: open, High: close, Low: close,
			Close: close, Distribution: distribution}}
	}
	return []market.AssetBar{day(14, 20, 20, 1), day(15, 10, 10, 2), day(16, 10, 11, 2)}, nil
}

// TestBarsAreAdjustedForSplitsOnRequest: a split of 2 for 1 divides the
// sessions before it, or the raw bars are kept.
func TestBarsAreAdjustedForSplitsOnRequest(t *testing.T) {
	browse := app.NewBrowse(&world{}, &splitReader{})
	adjusted, err := browse.Bars(context.Background(), "ABCD3", time.Now(), 250, chart.Daily, true)
	if err != nil || len(adjusted) != 3 || adjusted[0].Close != 10 || adjusted[2].Close != 11 {
		t.Errorf("adjusted = %+v, %v", adjusted, err)
	}
	raw, _ := browse.Bars(context.Background(), "ABCD3", time.Now(), 250, chart.Daily, false)
	if raw[0].Close != 20 {
		t.Errorf("raw = %+v", raw)
	}
}
