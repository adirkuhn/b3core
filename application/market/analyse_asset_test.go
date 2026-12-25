package market_test

import (
	"context"
	"testing"
	"time"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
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

// volatileBars serves the bars of barsUntil with a volatility that rises from
// 0.20 to 0.80 and ends at today.
type volatileBars struct {
	barsUntil
	today float64
}

func (b volatileBars) Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error) {
	bars, _ := b.barsUntil.Bars(ctx, ticker, to, limit)
	for i := range bars {
		v := 0.20 + 0.60*float64(i)/float64(len(bars)-2)
		if i == len(bars)-1 {
			v = b.today
		}
		bars[i].Volatility = &v
	}
	return bars, nil
}

// TestAnalysisReadsTheVolatility: whether options are cheap or rich follows
// the thresholds of the settings.
func TestAnalysisReadsTheVolatility(t *testing.T) {
	tuesday, monday := calendar.Date(2026, 12, 22), calendar.Date(2026, 12, 21)
	at := barsUntil{last: monday, market: monday}
	for name, c := range map[string]struct {
		reader market.Reader
		values map[string]string
		want   strategy.Bracket
	}{
		"no volatility": {at, nil, strategy.Unknown},
		"cheap":         {volatileBars{at, 0.25}, nil, strategy.Low},
		"rich":          {volatileBars{at, 0.75}, nil, strategy.High},
		"fair":          {volatileBars{at, 0.40}, nil, strategy.Middle},
		"cheap by the settings": {volatileBars{at, 0.40}, map[string]string{settings.CheapIVRank: "0.5",
			settings.CheapIVPercentile: "0.5", settings.RichIVRank: "0.9", settings.RichIVPercentile: "0.9"}, strategy.Low},
	} {
		got, err := app.NewAnalyseAsset(&world{}, c.reader, stored{values: c.values}).Execute(t.Context(), "ABCD4", tuesday)
		if err != nil || got.Bracket != c.want {
			t.Errorf("%s: bracket %q, rank %+v, %v", name, got.Bracket, got.VolatilityRank, err)
		}
	}
}

// splitBars split 2 for 1 twenty sessions before the last.
type splitBars struct{ barsUntil }

func (b splitBars) Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error) {
	bars, _ := b.barsUntil.Bars(ctx, ticker, to, limit)
	for i := range bars {
		if i >= len(bars)-20 {
			bars[i].Open, bars[i].High, bars[i].Low, bars[i].Close, bars[i].Distribution = 5, 5.5, 4.5, 5, 1
		}
	}
	return bars, nil
}

// TestAnalysisReadsThroughASplit: the history before a split is divided by
// its ratio instead of being dropped.
func TestAnalysisReadsThroughASplit(t *testing.T) {
	monday := calendar.Date(2026, 12, 21)
	got, err := app.NewAnalyseAsset(&world{}, splitBars{barsUntil{last: monday, market: monday}}, stored{}).
		Execute(t.Context(), "ABCD4", calendar.Date(2026, 12, 22))
	if err != nil || got.Sessions != 80 || got.Chart == nil {
		t.Errorf("sessions = %d, chart = %v, %v", got.Sessions, got.Chart != nil, err)
	}
}

func TestAnAnalysisWithADirectionSaysWhatToWatch(t *testing.T) {
	monday := calendar.Date(2026, 12, 21)
	got, err := app.NewAnalyseAsset(&world{}, barsUntil{last: monday, market: monday}, stored{}).
		Execute(t.Context(), "ABCD4", calendar.Date(2026, 12, 22))
	if err != nil || got.Chart == nil {
		t.Fatalf("chart = %v, %v", got.Chart != nil, err)
	}
	if (got.Chart.Decision.Direction != "") != (got.Watch != nil) {
		t.Errorf("decision %+v, watch %+v", got.Chart.Decision, got.Watch)
	}
	if got.Watch != nil && got.Watch.History == nil {
		t.Error("a watch without its history")
	}
}
