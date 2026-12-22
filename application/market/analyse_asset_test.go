package market_test

import (
	"context"
	"testing"
	"time"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
)

// barsUntil serves 80 sessions of an asset that end on the last one, in a
// market whose newest session is market.
type barsUntil struct {
	market.Reader
	last, market time.Time
}

func (b barsUntil) LastSession(context.Context) (time.Time, error) { return b.market, nil }

func (b barsUntil) Bars(_ context.Context, ticker string, _ time.Time, _ int) ([]market.AssetBar, error) {
	out := make([]market.AssetBar, 80)
	d := b.last
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = market.AssetBar{Asset: market.Asset{Ticker: ticker}, Bar: chart.Bar{Date: d, Open: 10, High: 11, Low: 9, Close: 10}}
		d = calendar.PreviousSession(d)
	}
	return out, nil
}

// TestAnalysisTellsOutdatedPrices: prices are outdated when the market
// misses sessions, not when an illiquid asset did not trade.
func TestAnalysisTellsOutdatedPrices(t *testing.T) {
	tuesday := calendar.Date(2026, 12, 22)
	for name, c := range map[string]struct {
		last, market time.Time
		want         bool
	}{
		"current":                 {calendar.Date(2026, 12, 21), calendar.Date(2026, 12, 21), false},
		"market behind":           {calendar.Date(2025, 1, 28), calendar.Date(2025, 1, 28), true},
		"illiquid asset":          {calendar.Date(2026, 12, 17), calendar.Date(2026, 12, 21), false},
		"market behind, illiquid": {calendar.Date(2026, 12, 10), calendar.Date(2026, 12, 17), true},
	} {
		w := &world{}
		got, err := app.NewAnalyseAsset(w, barsUntil{last: c.last, market: c.market}, stored{}).Execute(t.Context(), "ABCD4", tuesday)
		if err != nil || got.Outdated != c.want || !got.Date.Equal(c.last) {
			t.Errorf("%s: outdated = %v, %v", name, got.Outdated, err)
		}
	}
}
