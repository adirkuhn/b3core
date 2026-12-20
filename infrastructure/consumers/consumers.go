// Package consumers handles events from the message bus.
package consumers

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/infrastructure/messaging"
	"github.com/adirkuhn/b3core/internal/eventwire"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// Handler reacts to one event type. Handle runs in a transaction of the event's
// tenant and takes effect once per event. It must not depend on event order.
type Handler interface {
	// Name identifies the consumer forever: changing it processes old events
	// again.
	Name() string
	EventType() string
	Handle(ctx context.Context, event eventwire.Envelope) error
}

// Policy controls redelivery.
type Policy struct {
	// AckWait is how long the server waits before it assumes a crash.
	AckWait time.Duration
	// RetryDelays are the pauses between deliveries. An event that still fails
	// after the last one becomes a dead letter.
	RetryDelays []time.Duration
}

// DefaultPolicy delivers an event up to five times over about six minutes.
var DefaultPolicy = Policy{
	AckWait:     30 * time.Second,
	RetryDelays: []time.Duration{time.Second, 10 * time.Second, time.Minute, 5 * time.Minute},
}

// Runner feeds events to handlers.
type Runner struct {
	js         jetstream.JetStream
	transactor application.Transactor
	policy     Policy
	log        *slog.Logger
}

// NewRunner returns a runner.
func NewRunner(js jetstream.JetStream, transactor application.Transactor, policy Policy, log *slog.Logger) *Runner {
	return &Runner{js: js, transactor: transactor, policy: policy, log: log}
}

// Run handles events until the context ends.
func (r *Runner) Run(ctx context.Context, handler Handler) {
	consume(ctx, r.js, r.log, messaging.EventStream, jetstream.ConsumerConfig{
		Durable:       handler.Name(),
		FilterSubject: eventwire.SubjectPrefix + handler.EventType(),
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       r.policy.AckWait,
		MaxDeliver:    len(r.policy.RetryDelays) + 1,
	}, func(ctx context.Context, msg jetstream.Msg, meta *jetstream.MsgMetadata) {
		r.process(ctx, handler, msg, meta)
	})
}

func (r *Runner) process(ctx context.Context, handler Handler, msg jetstream.Msg, meta *jetstream.MsgMetadata) {
	log := r.log.With("consumer", handler.Name(), "stream_sequence", meta.Sequence.Stream)
	event, err := eventwire.Decode(msg.Data())
	if err != nil {
		log.ErrorContext(ctx, "discarded unreadable event", "error", err)
		settle(ctx, log, msg.Term)
		return
	}
	log = log.With("event_id", event.EventID)

	// Stop before the server assumes a crash and delivers the event elsewhere.
	handleCtx, cancel := context.WithTimeout(ctx, r.policy.AckWait*8/10)
	defer cancel()
	err = r.handle(handleCtx, handler, event)
	if err == nil {
		settle(ctx, log, msg.Ack)
		return
	}
	attempt := int(meta.NumDelivered)
	log.WarnContext(ctx, "event handling failed", "attempt", attempt, "error", err)
	if attempt <= len(r.policy.RetryDelays) {
		settle(ctx, log, func() error { return msg.NakWithDelay(r.policy.RetryDelays[attempt-1]) })
		return
	}
	failed := newFailure(handler.Name(), event, meta.Sequence.Stream, attempt, err.Error())
	if err := publishFailure(ctx, r.js, failed); err != nil {
		// Left unsettled, the message triggers the server's advisory, which
		// leads to the same dead letter.
		log.ErrorContext(ctx, "could not publish dead letter", "error", err)
		return
	}
	settle(ctx, log, msg.Term)
}

// handle runs the handler unless this consumer has processed the event.
func (r *Runner) handle(ctx context.Context, handler Handler, event eventwire.Envelope) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return r.transactor.WithTenant(ctx, event.TenantID, func(ctx context.Context) error {
		tx, err := txctx.FromContext(ctx)
		if err != nil {
			return err
		}
		inserted := tx.Exec(`INSERT INTO processed_events (consumer, event_id, tenant_id)
			VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, handler.Name(), event.EventID, event.TenantID)
		if inserted.Error != nil {
			return fmt.Errorf("mark event as processed: %w", inserted.Error)
		}
		if inserted.RowsAffected == 0 {
			return nil
		}
		return handler.Handle(ctx, event)
	})
}
