package consumers_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/infrastructure/consumers"
	"github.com/adirkuhn/b3core/internal/eventwire"
	"github.com/adirkuhn/b3core/internal/txctx"
)

type alertCalls struct {
	kind     chart.SignalKind
	signal   events.SignalPayload
	tenant   uuid.UUID
	note     events.NotificationPayload
	origin   events.Origin
	detached bool
}

func (a *alertCalls) Execute(ctx context.Context, kind chart.SignalKind, s events.SignalPayload, o events.Origin) error {
	_, err := txctx.FromContext(ctx)
	a.kind, a.signal, a.origin, a.detached = kind, s, o, err != nil
	return nil
}

type deliverCalls struct{ *alertCalls }

func (d deliverCalls) Execute(ctx context.Context, tenant uuid.UUID, n events.NotificationPayload, o events.Origin) error {
	_, err := txctx.FromContext(ctx)
	d.tenant, d.note, d.origin, d.detached = tenant, n, o, err != nil
	return nil
}

func envelope(t *testing.T, typ string, payload any) eventwire.Envelope {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return eventwire.Envelope{EventID: uuid.New(), Type: typ, TenantID: uuid.New(), ActorURI: "urn:b3lab:system", CorrelationID: uuid.New(), Payload: raw}
}

func TestAlertHandlersLeaveTheTransactionOfTheEvent(t *testing.T) {
	calls := &alertCalls{}
	handlers := consumers.Handlers(consumers.Deps{Notifier: calls, Deliverer: deliverCalls{calls}})
	byType := map[string]consumers.Handler{}
	for _, h := range handlers {
		byType[h.EventType()] = h
	}
	inTx := txctx.With(t.Context(), &gorm.DB{}) // the runner's transaction of the event
	signal := events.SignalPayload{Ticker: "PETR4", Setup: "rsi_early_breakout", Direction: "bullish", Date: "2026-12-23", Level: new(38.5)}
	event := envelope(t, events.TypeSignalConfirmed, signal)
	if err := byType[events.TypeSignalConfirmed].Handle(inTx, event); err != nil {
		t.Fatal(err)
	}
	if calls.kind != chart.SignalConfirmed || calls.signal.Ticker != "PETR4" || *calls.signal.Level != 38.5 || !calls.detached || calls.origin.CausationID.UUID != event.EventID {
		t.Errorf("confirmed: %+v", calls)
	}
	if err := byType[events.TypeSignalDetected].Handle(inTx, envelope(t, events.TypeSignalDetected, signal)); err != nil || calls.kind != chart.SignalDetected {
		t.Errorf("detected: %v %+v", err, calls)
	}
	note := events.NotificationPayload{NotificationID: uuid.New(), UserID: uuid.New()}
	sent := envelope(t, events.TypeNotificationCreated, note)
	if err := byType[events.TypeNotificationCreated].Handle(inTx, sent); err != nil || calls.note != note || calls.tenant != sent.TenantID || !calls.detached {
		t.Errorf("sent: %v %+v", err, calls)
	}
	if err := byType[events.TypeSignalDetected].Handle(inTx, eventwire.Envelope{Payload: []byte("{")}); err == nil {
		t.Error("a bad payload passes")
	}
}

func TestEveryHandlerHasAUniqueName(t *testing.T) {
	seen := map[string]bool{}
	for _, h := range consumers.Handlers(consumers.Deps{}) {
		if seen[h.Name()] {
			t.Errorf("name %s twice", h.Name())
		}
		seen[h.Name()] = true
	}
}
