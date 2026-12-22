package market_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/market"
)

func TestImportIntraday(t *testing.T) {
	daily := func(ticker string) market.AssetBar {
		return market.AssetBar{Asset: market.Asset{Ticker: ticker}, Bar: chart.Bar{Open: 10, High: 10, Low: 10, Close: 10}, Quantity: 100}
	}
	candles := func(ticker string, quantity int64) market.IntradayDay {
		return market.IntradayDay{Ticker: ticker, Bars: []market.IntradayBar{{Open: 10, High: 10, Low: 10, Close: 10, Quantity: quantity}}}
	}
	day := market.Day{Assets: []market.AssetBar{daily("ABCD3"), daily("WXYZ4")}}
	for name, tt := range map[string]struct {
		found    []market.IntradayDay
		stored   int
		complete bool
	}{
		"complete":     {[]market.IntradayDay{candles("ABCD3", 100), candles("WXYZ4", 100)}, 2, true},
		"with a hole":  {[]market.IntradayDay{candles("ABCD3", 100), candles("WXYZ4", 60)}, 1, false},
		"with a hole2": {[]market.IntradayDay{candles("ABCD3", 100)}, 1, false},
	} {
		w := &world{day: day, intraday: tt.found}
		n, err := app.NewImportIntraday(w, w.store()).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin})
		if err != nil || n != tt.stored || len(w.savedIntraday) != tt.stored || w.savedIntraday[0].Ticker != "ABCD3" || w.complete != tt.complete ||
			!slices.Equal(w.events, []string{"market.intraday_bars.imported"}) {
			t.Errorf("%s: %d, %v, %+v", name, n, err, w)
		}
	}
	for name, w := range map[string]*world{"no daily prices": {}, "no file": {day: day, sourceErr: market.ErrNotPublished}} {
		if _, err := app.NewImportIntraday(w, w.store()).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin}); !errors.Is(err, market.ErrNotPublished) || w.events != nil {
			t.Errorf("%s: %v, %v", name, err, w.events)
		}
	}
}

// Older trades are no longer online, so asking for them would only fail.
func TestImportHistoryPlansOnlyTheTradesThatAreOnline(t *testing.T) {
	var all []time.Time
	for d := calendar.Date(2026, 11, 2); d.Before(calendar.Date(2026, 12, 22)); d = d.AddDate(0, 0, 1) {
		all = append(all, d)
	}
	w := &world{sessions: all, fileSessions: map[market.ReferenceFile][]time.Time{market.PremiumFile: all, market.PriceReport: all}}
	n, err := app.NewImportHistory(app.NewImportRates(w, w.store()), w, stored{}, w.store()).Execute(t.Context(), app.ImportInput{Date: all[0], Origin: origin})
	if err != nil || len(w.planned) != market.IntradaySessions || n != market.IntradaySessions-1 {
		t.Fatalf("%d planned, %d counted, %v", len(w.planned), n, err)
	}
	if first := w.planned[0]; first.Job != jobs.Intraday || !first.ReferenceDate.Equal(calendar.Date(2026, 11, 24)) {
		t.Errorf("first = %+v", first)
	}
}

// candleReader implements what Browse.Intraday needs.
type candleReader struct {
	market.Reader
	sessions int
	bars     []market.IntradayBar
}

func (r *candleReader) Asset(_ context.Context, ticker string) (market.AssetBar, error) {
	if ticker != "ABCD3" {
		return market.AssetBar{}, market.ErrAssetNotFound
	}
	return market.AssetBar{}, nil
}

func (r *candleReader) IntradayBars(_ context.Context, _ string, _ time.Time, sessions int) ([]market.IntradayBar, error) {
	r.sessions = sessions
	return r.bars, nil
}

func TestBrowseIntradayLimitsTheAnswer(t *testing.T) {
	r := &candleReader{}
	for i := range 3000 {
		r.bars = append(r.bars, market.IntradayBar{Start: calendar.At(calendar.Date(2026, 1, 1).AddDate(0, 0, i/96), 600+i%96*5), Close: float64(i)})
	}
	uc := app.NewBrowse(&world{}, r)
	got, err := uc.Intraday(t.Context(), "ABCD3", friday, 1300, 5)
	if err != nil || len(got) != 2600 || got[2599].Close != 2999 || r.sessions != 31 {
		t.Errorf("%d candles of %d sessions, %v", len(got), r.sessions, err)
	}
	if got, err = uc.Intraday(t.Context(), "ABCD3", friday, 3, 240); err != nil || r.sessions != 3 || len(got) != 63 {
		t.Errorf("%d candles of %d sessions, %v", len(got), r.sessions, err)
	}
	if _, err := uc.Intraday(t.Context(), "NONE3", friday, 3, 5); !errors.Is(err, market.ErrAssetNotFound) {
		t.Errorf("error = %v", err)
	}
}
