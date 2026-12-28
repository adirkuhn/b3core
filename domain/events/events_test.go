package events_test

import (
	"errors"
	"reflect"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/events"
)

func TestNewTenantCreated(t *testing.T) {
	tenantID := uuid.New()
	origin := events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	got, err := events.NewTenantCreated(tenantID, origin, at)
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	if got.ID.Version() != 7 {
		t.Errorf("event ID version = %d, want 7", got.ID.Version())
	}
	want := events.Event{
		ID:            got.ID,
		TenantID:      tenantID,
		Type:          "tenancy.tenant.created",
		SchemaVersion: 1,
		EntityURI:     "urn:b3lab:tenant:" + tenantID.String(),
		Origin:        origin,
		OccurredAt:    at,
		Payload:       events.TenantCreatedPayload{TenantID: tenantID},
	}
	if got != want {
		t.Errorf("event = %+v, want %+v", got, want)
	}
	if want := "urn:b3lab:event:" + got.ID.String(); got.URI() != want {
		t.Errorf("URI() = %q, want %q", got.URI(), want)
	}
}

func TestEventNeedsAnOrigin(t *testing.T) {
	for name, origin := range map[string]events.Origin{
		"no actor":       {CorrelationID: uuid.New()},
		"foreign actor":  {ActorURI: "someone", CorrelationID: uuid.New()},
		"no correlation": {ActorURI: "urn:b3lab:system"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := events.NewTenantCreated(uuid.New(), origin, time.Now())
			if !errors.Is(err, events.ErrInvalidOrigin) {
				t.Errorf("error = %v, want ErrInvalidOrigin", err)
			}
		})
	}
}

func TestCatalogIsWellFormed(t *testing.T) {
	catalog := events.Catalog()
	if len(catalog) == 0 {
		t.Fatal("catalog is empty")
	}
	var types []string
	name := regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
	for _, def := range catalog {
		types = append(types, def.Type)
		if !name.MatchString(def.Type) {
			t.Errorf("%q does not follow {domain}.{entity}.{verb}", def.Type)
		}
		if def.SchemaVersion < 1 || def.Description == "" {
			t.Errorf("%s needs a schema version and a description", def.Type)
		}
		payload := reflect.TypeOf(def.Payload)
		if payload == nil || payload.Kind() != reflect.Struct {
			t.Errorf("%s payload is not a struct", def.Type)
			continue
		}
		for field := range payload.Fields() {
			if field.Tag.Get("json") == "" || field.Tag.Get("doc") == "" {
				t.Errorf("%s.%s needs json and doc tags", payload.Name(), field.Name)
			}
		}
	}
	if !slices.IsSorted(types) || len(slices.Compact(slices.Clone(types))) != len(types) {
		t.Errorf("types are not sorted and unique: %v", types)
	}
}

func TestNewSignalEvents(t *testing.T) {
	origin := events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
	at := time.Date(2026, 12, 23, 21, 30, 0, 0, time.UTC)
	payload := events.SignalPayload{Ticker: "PETR4", Setup: "rsi_early_breakout", Direction: "bullish", Date: "2026-12-23", Level: new(38.5)}
	uri := "urn:b3lab:signal:PETR4:rsi_early_breakout:bullish:2026-12-23"
	detected, err := events.NewSignalDetected(uuid.New(), uri, payload, origin, at)
	if err != nil || detected.Type != "chart.signal.detected" || detected.EntityURI != uri || detected.Payload != payload {
		t.Errorf("NewSignalDetected() = %+v, %v", detected, err)
	}
	payload.ConfirmedOn = "2026-12-24"
	confirmed, err := events.NewSignalConfirmed(uuid.New(), uri, payload, origin, at)
	if err != nil || confirmed.Type != "chart.signal.confirmed" || confirmed.Payload != payload {
		t.Errorf("NewSignalConfirmed() = %+v, %v", confirmed, err)
	}
}

func TestNewSignalPreviewed(t *testing.T) {
	origin := events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
	at := time.Date(2026, 12, 28, 15, 42, 0, 0, time.UTC)
	user, id := uuid.New(), uuid.New()
	payload := events.SignalPreviewPayload{NotificationID: id, UserID: user, Ticker: "PETR4", Setup: "rsi_early_breakout", Direction: "bullish",
		Date: "2026-12-28", Level: 43, Price: 41.6, QuotedAt: at.Format(time.RFC3339)}
	got, err := events.NewSignalPreviewed(uuid.New(), payload, origin, at)
	if err != nil || got.Type != "chart.signal.previewed" || got.EntityURI != "urn:b3lab:notification:"+id.String() || got.Payload != payload {
		t.Errorf("NewSignalPreviewed() = %+v, %v", got, err)
	}
}

func TestNewAlertEvents(t *testing.T) {
	origin := events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
	tenant, user, id := uuid.New(), uuid.New(), uuid.New()
	at := time.Date(2026, 12, 23, 21, 30, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		build func() (events.Event, error)
		typ   string
		uri   string
	}{
		"created":   {func() (events.Event, error) { return events.NewNotificationCreated(tenant, id, user, origin, at) }, "alert.notification.created", "urn:b3lab:notification:" + id.String()},
		"read":      {func() (events.Event, error) { return events.NewNotificationsRead(tenant, user, 3, origin, at) }, "alert.notifications.read", "urn:b3lab:user:" + user.String()},
		"saved":     {func() (events.Event, error) { return events.NewAlertRuleSaved(tenant, user, origin, at) }, "alert.rule.saved", "urn:b3lab:user:" + user.String()},
		"removed":   {func() (events.Event, error) { return events.NewAlertRuleRemoved(tenant, user, origin, at) }, "alert.rule.removed", "urn:b3lab:user:" + user.String()},
		"requested": {func() (events.Event, error) { return events.NewTelegramLinkRequested(tenant, user, origin, at) }, "alert.telegram.link_requested", "urn:b3lab:user:" + user.String()},
		"linked":    {func() (events.Event, error) { return events.NewTelegramLinked(tenant, user, origin, at) }, "alert.telegram.linked", "urn:b3lab:user:" + user.String()},
		"unlinked":  {func() (events.Event, error) { return events.NewTelegramUnlinked(tenant, user, origin, at) }, "alert.telegram.unlinked", "urn:b3lab:user:" + user.String()},
	} {
		got, err := tc.build()
		if err != nil || got.Type != tc.typ || got.EntityURI != tc.uri || got.TenantID != tenant {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
}

func TestNewWatchEvents(t *testing.T) {
	origin := events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
	tenant, user := uuid.New(), uuid.New()
	at := time.Date(2026, 12, 23, 21, 30, 0, 0, time.UTC)
	item := events.WatchPayload{UserID: user, Ticker: "PETR4"}
	entry := events.WatchPayload{UserID: user, Ticker: "PETR4", Structure: "fence"}
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		build func() (events.Event, error)
		typ   string
		uri   string
	}{
		"item saved":    {func() (events.Event, error) { return events.NewWatchItemSaved(tenant, item, origin, at) }, "watch.item.saved", "urn:b3lab:user:" + user.String() + ":watch:PETR4"},
		"item removed":  {func() (events.Event, error) { return events.NewWatchItemRemoved(tenant, item, origin, at) }, "watch.item.removed", "urn:b3lab:user:" + user.String() + ":watch:PETR4"},
		"entry saved":   {func() (events.Event, error) { return events.NewWatchEntrySaved(tenant, entry, origin, at) }, "watch.entry.saved", "urn:b3lab:user:" + user.String() + ":watch:PETR4:fence"},
		"entry removed": {func() (events.Event, error) { return events.NewWatchEntryRemoved(tenant, entry, origin, at) }, "watch.entry.removed", "urn:b3lab:user:" + user.String() + ":watch:PETR4:fence"},
		"session":       {func() (events.Event, error) { return events.NewSessionAnalysed(tenant, day, origin, at) }, "market.session.analysed", "urn:b3lab:session:2026-12-23"},
		"watch checked": {func() (events.Event, error) { return events.NewWatchChecked(tenant, day, 4, origin, at) }, "watch.session.checked", "urn:b3lab:session:2026-12-23"},
		"trade planned": {func() (events.Event, error) {
			return events.NewTradePlanned(tenant, events.TradePayload{TradeID: user}, origin, at)
		}, "journal.trade.planned", "urn:b3lab:trade:" + user.String()},
		"realtime bars": {func() (events.Event, error) {
			return events.NewRealtimeBarsReceived(tenant, events.RealtimeBarsPayload{UserID: user, Bars: 3}, origin, at)
		}, "realtime.bars.received", "urn:b3lab:user:" + user.String()},
		"quotes checked":  {func() (events.Event, error) { return events.NewQuotesChecked(tenant, day, 1, origin, at) }, "watch.quotes.checked", "urn:b3lab:session:2026-12-23"},
		"journal checked": {func() (events.Event, error) { return events.NewJournalChecked(tenant, day, 2, origin, at) }, "journal.session.checked", "urn:b3lab:session:2026-12-23"},
	} {
		e, err := tc.build()
		if err != nil || e.Type != tc.typ || e.EntityURI != tc.uri || e.TenantID != tenant {
			t.Errorf("%s: %+v, %v", name, e, err)
		}
	}
}
