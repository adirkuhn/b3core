package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
	"github.com/adirkuhn/b3core/internal/eventwire"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// EventRow is a row of domain_events.
type EventRow struct {
	EventID       uuid.UUID
	TenantID      uuid.UUID
	Type          string
	SchemaVersion int
	EntityURI     string
	ActorURI      string
	CorrelationID uuid.UUID
	CausationID   uuid.NullUUID
	OccurredAt    time.Time
	Payload       []byte
}

// Envelope returns the message for this event.
func (r EventRow) Envelope() eventwire.Envelope {
	return eventwire.Envelope{
		EventID:       r.EventID,
		Type:          r.Type,
		URI:           urn.New("event", r.EventID),
		SchemaVersion: r.SchemaVersion,
		TenantID:      r.TenantID,
		EntityURI:     r.EntityURI,
		ActorURI:      r.ActorURI,
		CorrelationID: r.CorrelationID,
		CausationID:   r.CausationID,
		OccurredAt:    r.OccurredAt,
		Payload:       r.Payload,
	}
}

// EventStore reads the event history.
type EventStore struct{}

// Envelope returns a stored event of the current tenant.
func (EventStore) Envelope(ctx context.Context, eventID uuid.UUID) (eventwire.Envelope, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return eventwire.Envelope{}, err
	}
	var row EventRow
	if err := tx.Table("domain_events").Take(&row, "event_id = ?", eventID).Error; err != nil {
		return eventwire.Envelope{}, fmt.Errorf("load event %s: %w", eventID, err)
	}
	return row.Envelope(), nil
}
