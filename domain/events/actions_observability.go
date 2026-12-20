package events

import (
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// DeadLetterPayload is the payload of the dead letter events.
type DeadLetterPayload struct {
	DeadLetterID uuid.UUID `json:"dead_letter_id" doc:"The resolved dead letter"`
	EventID      uuid.UUID `json:"event_id" doc:"The event that could not be delivered"`
}

// TypeDeadLetterRetried is the event that asks for another delivery.
const TypeDeadLetterRetried = "observability.dead_letter.retried"

var (
	deadLetterRetried = define(Definition{
		Type:          TypeDeadLetterRetried,
		SchemaVersion: 1,
		Description:   "An operator asked to deliver a failed event again.",
		Payload:       DeadLetterPayload{},
	})
	deadLetterArchived = define(Definition{
		Type:          "observability.dead_letter.archived",
		SchemaVersion: 1,
		Description:   "An operator closed a failed event without delivering it again.",
		Payload:       DeadLetterPayload{},
	})
)

// NewDeadLetterRetried reports that a failed event must be delivered again.
func NewDeadLetterRetried(tenantID uuid.UUID, payload DeadLetterPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(deadLetterRetried, tenantID, urn.New("dead_letter", payload.DeadLetterID), origin, at, payload)
}

// NewDeadLetterArchived reports that a failed event was closed.
func NewDeadLetterArchived(tenantID uuid.UUID, payload DeadLetterPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(deadLetterArchived, tenantID, urn.New("dead_letter", payload.DeadLetterID), origin, at, payload)
}
