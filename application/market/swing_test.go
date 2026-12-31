package market_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/swing"
	"github.com/adirkuhn/b3core/domain/watch"
)

// swings implements the ports of the scan of the swing trades in memory.
type swings struct {
	world
	bars     map[string][]market.AssetBar
	liquid   []string
	later    bool
	saved    []swing.Reading
	payloads []events.SwingScannedPayload
}

func (s *swings) Liquid(context.Context, time.Time, int, float64) ([]string, error) {
	return s.liquid, nil
}

func (s *swings) Traded(context.Context, time.Time) ([]string, error) {
	var out []string
	for ticker := range s.bars {
		out = append(out, ticker)
	}
	slices.Sort(out)
	return out, nil
}

func (s *swings) Bars(_ context.Context, ticker string, _ time.Time, limit int) ([]market.AssetBar, error) {
	if !s.inTx || limit != swing.Bars {
		return nil, errors.New("the scan reads the bars of the whole history in a transaction")
	}
	return s.bars[ticker], nil
}

func (s *swings) Replace(_ context.Context, _ time.Time, readings []swing.Reading) (bool, error) {
	if s.later {
		return false, nil
	}
	s.saved = readings
	return true, nil
}

func (s *swings) List(context.Context, []string, int) ([]swing.Listed, error) { return nil, nil }

func (s *swings) Record(_ context.Context, e events.Event) error {
	s.payloads = append(s.payloads, e.Payload.(events.SwingScannedPayload))
	return nil
}

func TestScanSwingReadsEveryShareAndCountsTheLiquidOnes(t *testing.T) {
	s := &swings{liquid: []string{"PETR4"}, bars: map[string][]market.AssetBar{
		"PETR4": sessionsUntil("PETR4", friday, 300), "XFUN11": sessionsUntil("XFUN11", friday, 300), "NEWS3": sessionsUntil("NEWS3", friday, 20)}}
	uc := app.NewScanSwing(s, s, s, stored{}, s, s)
	if _, err := uc.Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin}); err != nil {
		t.Fatal(err)
	}
	if len(s.saved) != 3 || s.saved[0].Ticker != "NEWS3" || s.saved[0].Missing.Cause != swing.ShortHistory || s.saved[2].Ticker != "XFUN11" {
		t.Errorf("saved %+v", s.saved)
	}
	if len(s.payloads) != 1 || s.payloads[0].Shares != 3 || s.payloads[0].Session != friday.Format(time.DateOnly) {
		t.Errorf("payloads = %+v", s.payloads)
	}
}

func TestScanSwingWaitsForThePricesAndKeepsALaterSession(t *testing.T) {
	s := &swings{}
	uc := app.NewScanSwing(s, s, s, stored{}, s, s)
	if _, err := uc.Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin}); !errors.Is(err, market.ErrNotPublished) {
		t.Errorf("without prices: %v", err)
	}
	s = &swings{later: true, liquid: []string{"PETR4"}, bars: map[string][]market.AssetBar{"PETR4": sessionsUntil("PETR4", friday, 90)}}
	uc = app.NewScanSwing(s, s, s, stored{}, s, s)
	if n, err := uc.Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin}); err != nil || n != 0 || len(s.payloads) != 0 {
		t.Errorf("an older session: %d, %v, %+v", n, err, s.payloads)
	}
}

type listedSwings struct {
	*listedSignals
	found   []swing.Listed
	tickers []string
	top     int
}

func (l *listedSwings) Replace(context.Context, time.Time, []swing.Reading) (bool, error) {
	return false, nil
}

func (l *listedSwings) List(_ context.Context, tickers []string, top int) ([]swing.Listed, error) {
	if l.tenant != settings.SystemTenant {
		return nil, errors.New("the ideas belong to the system tenant")
	}
	l.tickers, l.top = tickers, top
	return l.found, nil
}

func listed(ticker string, rate *float64, d chart.Direction) swing.Listed {
	l := swing.Listed{Reading: swing.Reading{Ticker: ticker, Session: friday, Close: 10}}
	if d == "" {
		l.Missing = &swing.Missing{Cause: swing.NoSetup}
		return l
	}
	l.Ideas = []swing.Idea{{Plan: swing.Plan{Setup: swing.Trend, Direction: d}, Odds: swing.Odds{Rate: rate, Average: rate, Cases: 20}}}
	return l
}

func names(items []app.SwingItem) (out []string) {
	for _, i := range items {
		out = append(out, i.Ticker)
	}
	return out
}

func TestTheWatchedSharesComeApartAndTheSurestFirst(t *testing.T) {
	signals := &listedSignals{watched: []watch.Item{{Ticker: "VALE3"}, {Ticker: "GONE3"}, {Ticker: "ABCD3"}, {Ticker: "PETR4"}}}
	l := &listedSwings{listedSignals: signals, found: []swing.Listed{
		listed("ABCD3", nil, ""), listed("BBAS3", nil, chart.Bullish), listed("BBDC4", new(0.4), chart.Bullish), listed("ITUB4", new(0.5), chart.Bearish),
		listed("PETR4", new(0.38), chart.Bullish), listed("VALE3", new(0.44), chart.Bearish), listed("WEGE3", nil, "")}}
	uc := app.NewBrowseSwing(l, l, settingsOf{signals}, watchedBy{signals, reader})
	got, err := uc.List(t.Context(), reader, swing.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"VALE3", "PETR4", "ABCD3", "GONE3"}; !slices.Equal(names(got.Watched), want) {
		t.Errorf("watched = %v, want %v", names(got.Watched), want)
	}
	if want := []string{"ITUB4", "BBDC4", "BBAS3"}; !slices.Equal(names(got.MostTraded), want) {
		t.Errorf("most traded = %v, want %v", names(got.MostTraded), want)
	}
	if got.Watched[3].Missing.Cause != swing.NotRead || !got.Session.Equal(friday) || l.top != 50 || len(l.tickers) != 4 {
		t.Errorf("list = %+v, asked %v and %d", got, l.tickers, l.top)
	}
	got, err = uc.List(t.Context(), reader, swing.Filter{Direction: chart.Bullish})
	if err != nil || !slices.Equal(names(got.Watched), []string{"PETR4"}) || !slices.Equal(names(got.MostTraded), []string{"BBDC4", "BBAS3"}) {
		t.Errorf("purchases = %v and %v, %v", names(got.Watched), names(got.MostTraded), err)
	}
	other := reader
	other.UserID = uuid.New()
	if _, err := uc.List(t.Context(), other, swing.Filter{}); err == nil {
		t.Error("the watchlist of another user was read")
	}
}
