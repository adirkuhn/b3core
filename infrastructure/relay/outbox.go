package relay

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/domain/urn"
	"github.com/adirkuhn/b3core/internal/eventwire"
)

// entry is an outbox row joined with its event.
type entry struct {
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
	Attempts      int
}

func (e entry) envelope() eventwire.Envelope {
	return eventwire.Envelope{
		EventID:       e.EventID,
		Type:          e.Type,
		URI:           urn.New("event", e.EventID),
		SchemaVersion: e.SchemaVersion,
		TenantID:      e.TenantID,
		EntityURI:     e.EntityURI,
		ActorURI:      e.ActorURI,
		CorrelationID: e.CorrelationID,
		CausationID:   e.CausationID,
		OccurredAt:    e.OccurredAt,
		Payload:       e.Payload,
	}
}

// claim locks the next due entries until the transaction ends.
func claim(tx *gorm.DB) ([]entry, error) {
	var batch []entry
	err := tx.Raw(`
		SELECT e.event_id, e.tenant_id, e.type, e.schema_version, e.entity_uri, e.actor_uri,
		       e.correlation_id, e.causation_id, e.occurred_at, e.payload, o.attempts
		FROM outbox o
		JOIN domain_events e USING (event_id)
		WHERE o.status = 'pending' AND o.next_attempt_at <= now()
		ORDER BY o.next_attempt_at
		LIMIT ?
		FOR UPDATE OF o SKIP LOCKED`, BatchSize).Scan(&batch).Error
	return batch, err
}

func markPublished(tx *gorm.DB, e entry) error {
	return tx.Exec(`UPDATE outbox
		SET status = 'published', published_at = now(), attempts = attempts + 1, last_error = NULL
		WHERE event_id = ?`, e.EventID).Error
}

// markRejected schedules another attempt, or gives up after the last one.
func markRejected(tx *gorm.DB, e entry, reason string) error {
	attempts := e.Attempts + 1
	if attempts < MaxAttempts {
		return tx.Exec(`UPDATE outbox
			SET attempts = ?, last_error = ?, next_attempt_at = now() + make_interval(secs => ?)
			WHERE event_id = ?`, attempts, reason, backoff(attempts).Seconds(), e.EventID).Error
	}
	err := tx.Exec("UPDATE outbox SET status = 'dead', attempts = ?, last_error = ? WHERE event_id = ?",
		attempts, reason, e.EventID).Error
	if err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO dead_letters (id, event_id, tenant_id, source, reason, attempts)
		VALUES (?, ?, ?, 'relay', ?, ?)`,
		uuid.Must(uuid.NewV7()), e.EventID, e.TenantID, reason, attempts).Error
}
