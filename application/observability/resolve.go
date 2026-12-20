// Package observability contains the use cases for delivery failures.
package observability

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/observability"
)

// DeadLetterInput selects the dead letter to resolve.
type DeadLetterInput struct {
	TenantID     uuid.UUID
	DeadLetterID uuid.UUID
	Origin       events.Origin
}

// resolver holds what retrying and archiving have in common.
type resolver struct {
	transactor  application.Transactor
	deadLetters observability.Repository
	recorder    events.Recorder
	clock       application.Clock

	change   func(observability.DeadLetter, time.Time) (observability.DeadLetter, error)
	newEvent func(uuid.UUID, events.DeadLetterPayload, events.Origin, time.Time) (events.Event, error)
}

func (r resolver) execute(ctx context.Context, input DeadLetterInput) error {
	return r.transactor.WithTenant(ctx, input.TenantID, func(ctx context.Context) error {
		now := r.clock.Now()
		found, err := r.deadLetters.FindForUpdate(ctx, input.DeadLetterID)
		if err != nil {
			return err
		}
		resolved, err := r.change(found, now)
		if err != nil {
			return err
		}
		payload := events.DeadLetterPayload{DeadLetterID: resolved.ID, EventID: resolved.EventID}
		event, err := r.newEvent(input.TenantID, payload, input.Origin, now)
		if err != nil {
			return err
		}
		if err := r.deadLetters.SaveResolution(ctx, resolved); err != nil {
			return err
		}
		return r.recorder.Record(ctx, event)
	})
}
