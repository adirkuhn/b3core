package consumers

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/internal/eventwire"
	"github.com/adirkuhn/b3core/internal/tenant"
)

// Notifier turns a signal into notifications of the users who asked for it.
type Notifier interface {
	Execute(ctx context.Context, kind chart.SignalKind, signal events.SignalPayload, origin events.Origin) error
}

// Deliverer sends a notification to Telegram.
type Deliverer interface {
	Execute(ctx context.Context, tenant uuid.UUID, notification events.NotificationPayload, origin events.Origin) error
}

func originOf(event eventwire.Envelope) events.Origin {
	return events.Origin{ActorURI: event.ActorURI, CorrelationID: event.CorrelationID, CausationID: uuid.NullUUID{UUID: event.EventID, Valid: true}}
}

// SignalNotifier handles one kind of signal. The notifications belong to
// other tenants than the event, so the work leaves the transaction of the
// event and opens one per tenant; it adds nothing twice when it runs again.
type SignalNotifier struct {
	kind     chart.SignalKind
	notifier Notifier
}

var _ Handler = (*SignalNotifier)(nil)

// NewSignalDetectedNotifier handles chart.signal.detected.
func NewSignalDetectedNotifier(n Notifier) *SignalNotifier {
	return &SignalNotifier{chart.SignalDetected, n}
}

// NewSignalConfirmedNotifier handles chart.signal.confirmed.
func NewSignalConfirmedNotifier(n Notifier) *SignalNotifier {
	return &SignalNotifier{chart.SignalConfirmed, n}
}

// Name implements Handler.
func (h *SignalNotifier) Name() string { return "alert_notifier_" + string(h.kind) }

// EventType implements Handler.
func (h *SignalNotifier) EventType() string {
	if h.kind == chart.SignalConfirmed {
		return events.TypeSignalConfirmed
	}
	return events.TypeSignalDetected
}

// Handle implements Handler.
func (h *SignalNotifier) Handle(ctx context.Context, event eventwire.Envelope) error {
	var payload events.SignalPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	return h.notifier.Execute(tenant.Detached(ctx), h.kind, payload, originOf(event))
}

// TelegramSender sends each notification that its user wants on Telegram.
// The message goes out after the transaction of the event is left, so that
// no connection waits on Telegram.
type TelegramSender struct {
	deliverer Deliverer
}

var _ Handler = (*TelegramSender)(nil)

// NewTelegramSender returns the handler.
func NewTelegramSender(d Deliverer) *TelegramSender { return &TelegramSender{d} }

// Name implements Handler.
func (*TelegramSender) Name() string { return "telegram_sender" }

// EventType implements Handler.
func (*TelegramSender) EventType() string { return events.TypeNotificationCreated }

// Handle implements Handler.
func (h *TelegramSender) Handle(ctx context.Context, event eventwire.Envelope) error {
	var payload events.NotificationPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	return h.deliverer.Execute(tenant.Detached(ctx), event.TenantID, payload, originOf(event))
}
