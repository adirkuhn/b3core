// Package events defines the domain events and their catalog.
package events

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// ErrInvalidOrigin means that an event does not say who or what caused it.
var ErrInvalidOrigin = errors.New("events: origin needs an actor URI and a correlation ID")

// Origin tells who caused an event and which operation it belongs to.
type Origin struct {
	ActorURI      string
	CorrelationID uuid.UUID
	// CausationID is the event that led to this one, if any.
	CausationID uuid.NullUUID
}

// Event is an immutable fact about an entity.
type Event struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	Type          string
	SchemaVersion int
	EntityURI     string
	Origin        Origin
	OccurredAt    time.Time
	Payload       any
}

func newEvent(def Definition, tenantID uuid.UUID, entityURI string, origin Origin, at time.Time, payload any) (Event, error) {
	if !strings.HasPrefix(origin.ActorURI, urn.Prefix) || origin.CorrelationID == uuid.Nil {
		return Event{}, ErrInvalidOrigin
	}
	return Event{
		ID:            uuid.Must(uuid.NewV7()),
		TenantID:      tenantID,
		Type:          def.Type,
		SchemaVersion: def.SchemaVersion,
		EntityURI:     entityURI,
		Origin:        origin,
		OccurredAt:    at,
		Payload:       payload,
	}, nil
}

// URI returns the canonical URI of the event.
func (e Event) URI() string {
	return urn.New("event", e.ID)
}

// Recorder stores events in the active transaction.
type Recorder interface {
	Record(ctx context.Context, event Event) error
}
