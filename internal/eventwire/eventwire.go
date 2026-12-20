// Package eventwire defines how events look on the message bus.
package eventwire

import (
	"encoding/json"
	"errors"
	"fmt"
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

// Decode parses an envelope and rejects one without its identifiers.
func Decode(data []byte) (Envelope, error) {
	var e Envelope
	if err := json.Unmarshal(data, &e); err != nil {
		return Envelope{}, fmt.Errorf("decode event: %w", err)
	}
	if e.EventID == uuid.Nil || e.TenantID == uuid.Nil || e.Type == "" {
		return Envelope{}, errors.New("decode event: missing event ID, tenant ID or type")
	}
	return e, nil
}
