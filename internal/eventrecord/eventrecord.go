// Package eventrecord stores domain events together with the state change that
// raised them. The relay publishes them later.
package eventrecord

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// Recorder implements events.Recorder on the transaction in the context.
type Recorder struct{}

var _ events.Recorder = Recorder{}

// Record adds the event to the history and to the outbox.
func (Recorder) Record(ctx context.Context, event events.Event) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(event.Payload)
	if err != nil {
		return fmt.Errorf("eventrecord: encode %s: %w", event.Type, err)
	}
	err = tx.Exec(`INSERT INTO domain_events
		(event_id, tenant_id, type, schema_version, entity_uri, actor_uri, correlation_id, causation_id, occurred_at, payload)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.ID, event.TenantID, event.Type, event.SchemaVersion, event.EntityURI, event.Origin.ActorURI,
		event.Origin.CorrelationID, event.Origin.CausationID, event.OccurredAt, string(payload)).Error
	if err != nil {
		return fmt.Errorf("eventrecord: store %s: %w", event.Type, err)
	}
	err = tx.Exec("INSERT INTO outbox (event_id, tenant_id) VALUES (?, ?)", event.ID, event.TenantID).Error
	if err != nil {
		return fmt.Errorf("eventrecord: enqueue %s: %w", event.Type, err)
	}
	return nil
}
