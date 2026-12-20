package consumers

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/internal/eventwire"
)

// EventReader loads stored events of the current tenant.
type EventReader interface {
	Envelope(ctx context.Context, eventID uuid.UUID) (eventwire.Envelope, error)
}

// Republisher sends an event with a chosen message ID.
type Republisher interface {
	PublishAs(ctx context.Context, event eventwire.Envelope, messageID string) error
}

// DeadLetterRetrier sends a failed event again after a retry was requested.
// Consumers that already handled the event skip it.
type DeadLetterRetrier struct {
	reader    EventReader
	publisher Republisher
}

var _ Handler = (*DeadLetterRetrier)(nil)

// NewDeadLetterRetrier returns the handler.
func NewDeadLetterRetrier(reader EventReader, publisher Republisher) *DeadLetterRetrier {
	return &DeadLetterRetrier{reader: reader, publisher: publisher}
}

// Name implements Handler.
func (*DeadLetterRetrier) Name() string { return "dead_letter_retrier" }

// EventType implements Handler.
func (*DeadLetterRetrier) EventType() string { return events.TypeDeadLetterRetried }

// Handle implements Handler.
func (h *DeadLetterRetrier) Handle(ctx context.Context, event eventwire.Envelope) error {
	var payload events.DeadLetterPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	failed, err := h.reader.Envelope(ctx, payload.EventID)
	if err != nil {
		return err
	}
	// The original message ID would be dropped as a duplicate. This one is new
	// for each retry, yet the same when this handler runs again.
	return h.publisher.PublishAs(ctx, failed, fmt.Sprintf("%s:retry:%s", payload.EventID, payload.DeadLetterID))
}
