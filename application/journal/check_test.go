package journal_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	appjournal "github.com/adirkuhn/b3core/application/journal"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// desk keeps the ports of the check in memory and checks that each runs in
// a tenant.
type desk struct {
	tenant *uuid.UUID
	trades map[uuid.UUID][]journal.Trade
	rules  map[uuid.UUID][]alerts.Rule
	notes  map[uuid.UUID][]alerts.Notification
	bars   map[string][]market.AssetBar
	marks  map[journal.Contract]journal.Mark
	events []events.Event
}

func (d *desk) WithTenant(ctx context.Context, tenant uuid.UUID, fn func(context.Context) error) error {
	if d.tenant != nil {
		return errors.New("nested transaction")
	}
	d.tenant = &tenant
	defer func() { d.tenant = nil }()
	return fn(ctx)
}

func (d *desk) inTenant() error {
	if d.tenant == nil {
		return errors.New("outside a transaction")
	}
	return nil
}

func (d *desk) Tenants(context.Context) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for t := range d.trades {
		out = append(out, t)
	}
	return out, d.inTenant()
}

func (d *desk) Open(context.Context) ([]journal.Trade, error) {
	return d.trades[*d.tenant], d.inTenant()
}

func (d *desk) Rules(context.Context) ([]alerts.Rule, error) { return d.rules[*d.tenant], d.inTenant() }

func (d *desk) AddNotification(_ context.Context, tenant uuid.UUID, n alerts.Notification) (bool, error) {
	if *d.tenant != tenant {
		return false, errors.New("wrong tenant")
	}
	for _, o := range d.notes[tenant] { // the unique key of the table
		if o.Kind == n.Kind && o.TradeID == n.TradeID && o.Leg == n.Leg && o.Date.Equal(n.Date) {
			return false, nil
		}
	}
	d.notes[tenant] = append(d.notes[tenant], n)
	return true, nil
}

func (d *desk) Told(_ context.Context, trade uuid.UUID, kind alerts.Kind, leg string, since time.Time) (bool, error) {
	for _, n := range d.notes[*d.tenant] {
		if n.TradeID == trade && n.Kind == kind && n.Leg == leg && !n.CreatedAt.Before(since) {
			return true, nil
		}
	}
	return false, d.inTenant()
}

func (d *desk) Bars(_ context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error) {
	var out []market.AssetBar
	for _, b := range d.bars[ticker] {
		if !b.Date.After(to) {
			out = append(out, b)
		}
	}
	return out[max(0, len(out)-limit):], d.inTenant()
}

func (d *desk) LastCloses(context.Context, []journal.Contract) (map[journal.Contract]journal.Mark, error) {
	return d.marks, d.inTenant()
}

func (d *desk) RateOn(context.Context, time.Time) (market.Rate, error) {
	return market.Rate{Selic: 0.15}, d.inTenant()
}

func (d *desk) All(context.Context) (map[string]string, error)          { return nil, d.inTenant() }
func (d *desk) Save(context.Context, settings.Definition, string) error { return nil }
func (d *desk) Delete(context.Context, string) (bool, error)            { return false, nil }

func (d *desk) Record(_ context.Context, e events.Event) error {
	d.events = append(d.events, e)
	return d.inTenant()
}

type at time.Time

func (a at) Now() time.Time { return time.Time(a) }

func bar(day time.Time, close float64) market.AssetBar {
	return market.AssetBar{Bar: chart.Bar{Date: day, Open: close, High: close, Low: close, Close: close}}
}

func TestTheJournalIsCheckedAfterEachSession(t *testing.T) {
	day := calendar.Date(2026, 12, 30)
	opened := calendar.Date(2026, 12, 21)
	expiry := calendar.Date(2027, 1, 15)
	tenant, ana, rui := uuid.New(), uuid.New(), uuid.New()
	planned := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	spread := journal.Trade{ID: uuid.New(), UserID: ana, Underlying: "ABCD4", Structure: strategy.BullPutSpread, OpenedOn: opened, Quantity: 100,
		Legs: []journal.Leg{
			{Position: 1, Side: strategy.Sell, Instrument: strategy.Put, Ticker: "ABCDM300", Strike: 30, Expiry: expiry, Quantity: 100, Entry: 12500},
			{Position: 2, Side: strategy.Buy, Instrument: strategy.Put, Ticker: "ABCDM280", Strike: 28, Expiry: expiry, Quantity: 100, Entry: 4500}},
		Plan: &journal.Plan{StopLoss: new(60.0), UpdatedAt: planned}}
	quiet := spread
	quiet.ID, quiet.UserID = uuid.New(), rui
	fence := func(opened time.Time) journal.Trade {
		return journal.Trade{ID: uuid.New(), UserID: ana, Underlying: "WXYZ3", Structure: strategy.Fence, OpenedOn: opened, Quantity: 1, EntryPrice: -1}
	}
	first, second := fence(calendar.Date(2026, 12, 21)), fence(calendar.Date(2026, 12, 23))
	d := &desk{
		trades: map[uuid.UUID][]journal.Trade{tenant: {spread, quiet, first, second}},
		rules:  map[uuid.UUID][]alerts.Rule{tenant: {{UserID: ana, RuleInput: alerts.RuleInput{Journal: true, Telegram: true}}, {UserID: rui, RuleInput: alerts.RuleInput{Bullish: true}}}},
		notes:  map[uuid.UUID][]alerts.Notification{},
		bars: map[string][]market.AssetBar{
			"ABCD4": {bar(calendar.Date(2026, 12, 29), 29.5), bar(day, 29)},
			"WXYZ3": {bar(calendar.Date(2026, 12, 21), 10), bar(calendar.Date(2026, 12, 23), 10.2), bar(calendar.Date(2026, 12, 29), 10.4), bar(day, 10.6)},
		},
		marks: map[journal.Contract]journal.Mark{
			{Ticker: "ABCDM300", Expiry: expiry}: {Price: 20000, Day: day},
			{Ticker: "ABCDM280", Expiry: expiry}: {Price: 6000, Day: day},
		},
	}
	now := time.Date(2026, 12, 30, 22, 0, 0, 0, time.UTC)
	origin := events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
	uc := appjournal.NewCheck(appjournal.CheckDeps{Transactor: d, Trades: d, Notifications: d, Bars: d, Marks: d, Rates: d, Settings: d,
		Recorder: d, Clock: at(now)})
	if err := uc.Execute(t.Context(), day, origin); err != nil {
		t.Fatal(err)
	}
	kinds := map[alerts.Kind]int{}
	for _, n := range d.notes[tenant] {
		if n.UserID != ana || n.ID == uuid.Nil || !n.CreatedAt.Equal(now) {
			t.Errorf("notification %+v", n)
		}
		kinds[n.Kind]++
	}
	// The stop and the roll of the spread, and the rise past the second lot.
	if len(d.notes[tenant]) != 3 || kinds[alerts.StopReached] != 1 || kinds[alerts.RollDue] != 1 || kinds[alerts.MeshStep] != 1 {
		t.Errorf("notifications = %+v", d.notes[tenant])
	}
	telegram, checked := 0, 0
	for _, e := range d.events {
		switch e.Type {
		case events.TypeNotificationCreated:
			telegram++
		case "journal.session.checked":
			checked++
		}
	}
	if telegram != 3 || checked != 1 {
		t.Errorf("events = %+v", d.events)
	}
	// Told once: a redelivered session tells nothing again.
	if err := uc.Execute(t.Context(), day, origin); err != nil || len(d.notes[tenant]) != 3 {
		t.Errorf("again: %d, %v", len(d.notes[tenant]), err)
	}
}
