// Package eventwire defines how events look on the message bus.
package eventwire

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// SubjectPrefix precedes the event type in NATS subjects.
const SubjectPrefix = "b3lab.events."

// Envelope is the JSON message of an event.
type Envelope struct {
	EventID       uuid.UUID       `json:"event_id"`
	Type          string          `json:"type"`
	URI           string          `json:"uri"`
	SchemaVersion int             `json:"schema_version"`
	TenantID      uuid.UUID       `json:"tenant_id"`
	EntityURI     string          `json:"entity_uri"`
	ActorURI      string          `json:"actor_uri"`
	CorrelationID uuid.UUID       `json:"correlation_id"`
	CausationID   uuid.NullUUID   `json:"causation_id"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Payload       json.RawMessage `json:"payload"`
}

// Subject returns the NATS subject of the event.
func (e Envelope) Subject() string {
	return SubjectPrefix + e.Type
}
