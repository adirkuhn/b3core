package realtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	apprealtime "github.com/adirkuhn/b3core/application/realtime"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
)

// now is 14:07 in São Paulo on Tuesday 2026-12-22.
var now = time.Date(2026, 12, 22, 17, 7, 30, 0, time.UTC)

var origin = events.Origin{ActorURI: "urn:b3lab:api-key:x", CorrelationID: uuid.New()}

type clock struct{}

func (clock) Now() time.Time { return now }

type inTenant struct{}

// desk keeps every port in memory.
type desk struct {
	tenant  uuid.UUID
	items   []watch.Item
	rule    *alerts.Rule
	bars    []realtime.Bar
	pruned  time.Time
	notes   []alerts.Notification
	events  []events.Event
	daily   []market.AssetBar
	settled map[string]string
}

func (d *desk) WithTenant(ctx context.Context, tenant uuid.UUID, fn func(context.Context) error) error {
	if ctx.Value(inTenant{}) != nil {
		return errors.New("nested transaction")
	}
	if tenant != settings.SystemTenant {
		d.tenant = tenant
	}
	return fn(context.WithValue(ctx, inTenant{}, tenant))
}

func in(ctx context.Context) error {
	if ctx.Value(inTenant{}) == nil {
		return errors.New("outside a transaction")
	}
	return nil
}

func (d *desk) List(ctx context.Context, _ uuid.UUID) ([]watch.Item, error) { return d.items, in(ctx) }

func (d *desk) Save(ctx context.Context, _, _ uuid.UUID, bars []realtime.Bar, _ time.Time) error {
	d.bars = append(d.bars, bars...)
	return in(ctx)
}

func (d *desk) Since(ctx context.Context, _ uuid.UUID, ticker string, from time.Time, limit int) ([]realtime.Bar, error) {
	var out []realtime.Bar
	for _, b := range d.bars {
		if b.Ticker == ticker && !b.At.Before(from) {
			out = append(out, b)
		}
	}
	return out[:min(len(out), limit)], in(ctx)
}

func (d *desk) Prune(ctx context.Context, _ uuid.UUID, before time.Time) error {
	d.pruned = before
	return in(ctx)
}

func (d *desk) Rule(ctx context.Context, _ uuid.UUID) (alerts.Rule, error) {
	if d.rule == nil {
		return alerts.Rule{}, alerts.ErrNoRule
	}
	return *d.rule, in(ctx)
}

func (d *desk) AddNotification(ctx context.Context, _ uuid.UUID, n alerts.Notification) (bool, error) {
	for _, o := range d.notes {
		if o.Kind == n.Kind && o.Ticker == n.Ticker && o.Mark == n.Mark && o.Date.Equal(n.Date) {
			return false, nil
		}
	}
	d.notes = append(d.notes, n)
	return true, in(ctx)
}

func (d *desk) Bars(ctx context.Context, _ string, _ time.Time, _ int) ([]market.AssetBar, error) {
	return d.daily, in(ctx)
}

func (d *desk) All(ctx context.Context) (map[string]string, error) { return d.settled, in(ctx) }
func (d *desk) Delete(context.Context, string) (bool, error)       { return false, nil }

func (d *desk) Record(ctx context.Context, e events.Event) error {
	d.events = append(d.events, e)
	return in(ctx)
}

type settingsOf struct{ *desk }

func (s settingsOf) Save(context.Context, settings.Definition, string) error { return nil }
func (s settingsOf) All(ctx context.Context) (map[string]string, error)      { return s.settled, in(ctx) }
func (s settingsOf) Delete(context.Context, string) (bool, error)            { return false, nil }

func deps(d *desk) apprealtime.Deps {
	return apprealtime.Deps{Transactor: d, Bars: d, Watchlist: d, Alerts: d, Daily: d, Settings: settingsOf{d}, Recorder: d, Clock: clock{}}
}

func five(hour, minute int, _, _ float64) time.Time {
	return time.Date(2026, 12, 22, hour, minute, 0, 0, time.UTC)
}

func TestAPushStoresTheBarsOfTheWatchlistAndTellsItsLevels(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	key := uuid.New()
	d := &desk{items: []watch.Item{{Ticker: "PETR4", BuyBelow: new(29.9), Entries: []watch.Entry{{Structure: strategy.Fence, Target: 1}}}},
		rule:  &alerts.Rule{UserID: user.UserID, RuleInput: alerts.RuleInput{WatchLevels: true, Telegram: true}},
		daily: []market.AssetBar{{Bar: chart.Bar{Date: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), Low: 30.5, High: 31}}}}
	push := apprealtime.NewPush(deps(d))
	bars := []realtime.Bar{
		{Ticker: "PETR4", At: five(13, 0, 0, 0), Open: 30.2, High: 30.4, Low: 30, Close: 30.1, Volume: 10},
		{Ticker: "PETR4", At: five(13, 5, 0, 0), Open: 30.1, High: 30.2, Low: 29.8, Close: 29.9, Volume: 10},
		{Ticker: "VALE3", At: five(13, 5, 0, 0), Open: 60, High: 60, Low: 60, Close: 60, Volume: 1},
	}
	in := apprealtime.PushInput{User: user, KeyID: key, Bars: bars, Origin: origin}
	got, err := push.Execute(context.Background(), in)
	if err != nil || got.Stored != 2 || got.Ignored != 1 || len(d.bars) != 2 || d.tenant != user.TenantID {
		t.Fatalf("push = %+v, %v, stored %v", got, err, d.bars)
	}
	if !d.pruned.Equal(now.Add(-30 * 24 * time.Hour)) {
		t.Errorf("pruned before %v", d.pruned)
	}
	// The low of the day reached the price to buy; the entries wait for the
	// prices of options.
	if len(d.notes) != 1 || d.notes[0].Kind != alerts.LevelReached || *d.notes[0].Price != 29.8 || d.notes[0].UserID != user.UserID ||
		!d.notes[0].Date.Equal(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)) || d.notes[0].Source != alerts.MT5 ||
		!d.notes[0].QuotedAt.Equal(five(13, 5, 0, 0)) {
		t.Errorf("notes = %+v", d.notes)
	}
	types := map[string]int{}
	for _, e := range d.events {
		types[e.Type]++
	}
	if types["realtime.bars.received"] != 1 || types[events.TypeNotificationCreated] != 1 {
		t.Errorf("events = %v", types)
	}
	// Once a day.
	if _, err := push.Execute(context.Background(), in); err != nil || len(d.notes) != 1 {
		t.Errorf("again: %v, %+v", err, d.notes)
	}
	in.Bars[0].At = in.Bars[0].At.Add(time.Minute)
	if _, err := push.Execute(context.Background(), in); !errors.Is(err, realtime.ErrInvalid) {
		t.Errorf("a bad bar: %v", err)
	}
}

func TestALevelBeyondTheSessionBeforeIsNotNews(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	d := &desk{items: []watch.Item{{Ticker: "PETR4", BuyBelow: new(29.9), UpdatedAt: now.Add(-72 * time.Hour)}},
		daily: []market.AssetBar{{Bar: chart.Bar{Date: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), Low: 29, High: 31}}}}
	_, err := apprealtime.NewPush(deps(d)).Execute(context.Background(), apprealtime.PushInput{User: user, Origin: origin,
		Bars: []realtime.Bar{{Ticker: "PETR4", At: five(13, 0, 0, 0), Open: 30, High: 30, Low: 29.5, Close: 30}}})
	if err != nil || len(d.notes) != 0 {
		t.Errorf("%v, %+v", err, d.notes)
	}
}

type at time.Time

func (a at) Now() time.Time { return time.Time(a) }

func TestBarsOfADayWithoutASessionTellNothing(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	eve := time.Date(2026, 12, 24, 17, 7, 30, 0, time.UTC)
	d := &desk{items: []watch.Item{{Ticker: "PETR4", BuyBelow: new(29.9)}},
		daily: []market.AssetBar{{Bar: chart.Bar{Date: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), Low: 30.5, High: 31}}}}
	deps := deps(d)
	deps.Clock = at(eve)
	got, err := apprealtime.NewPush(deps).Execute(context.Background(), apprealtime.PushInput{User: user, Origin: origin,
		Bars: []realtime.Bar{{Ticker: "PETR4", At: eve.Truncate(5 * time.Minute), Open: 30, High: 30, Low: 29.5, Close: 30}}})
	if err != nil || got.Stored != 1 || len(d.notes) != 0 {
		t.Errorf("%+v, %v, %+v", got, err, d.notes)
	}
}

func TestTheBarsAndTheTickersOfAUser(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	d := &desk{items: []watch.Item{{Ticker: "PETR4"}, {Ticker: "VALE3"}},
		bars: []realtime.Bar{{Ticker: "PETR4", At: now.Add(-50 * time.Hour)}, {Ticker: "PETR4", At: five(13, 0, 0, 0)}}}
	tickers, err := apprealtime.NewTickers(deps(d)).Execute(context.Background(), user)
	if err != nil || len(tickers) != 2 || tickers[0] != "PETR4" {
		t.Errorf("tickers = %v, %v", tickers, err)
	}
	got, err := apprealtime.NewBrowse(deps(d)).Execute(context.Background(), user, "PETR4")
	if err != nil || len(got) != 1 || !got[0].At.Equal(five(13, 0, 0, 0)) {
		t.Errorf("bars = %+v, %v", got, err)
	}
}
