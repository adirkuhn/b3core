package consumers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/infrastructure/messaging"
	"github.com/adirkuhn/b3core/internal/eventwire"
	"github.com/adirkuhn/b3core/internal/txctx"
)

const recorderRetryDelay = 5 * time.Second

var errUnreadable = errors.New("unreadable message")

// DeadLetterRecorder copies failed deliveries from the message bus into the
// database.
type DeadLetterRecorder struct {
	js         jetstream.JetStream
	transactor application.Transactor
	log        *slog.Logger
}

// NewDeadLetterRecorder returns a recorder.
func NewDeadLetterRecorder(js jetstream.JetStream, transactor application.Transactor, log *slog.Logger) *DeadLetterRecorder {
	return &DeadLetterRecorder{js: js, transactor: transactor, log: log}
}

// Run records dead letters until the context ends.
func (r *DeadLetterRecorder) Run(ctx context.Context) {
	consume(ctx, r.js, r.log, messaging.DeadLetterStream, jetstream.ConsumerConfig{
		Durable:    "dead_letter_recorder",
		AckPolicy:  jetstream.AckExplicitPolicy,
		AckWait:    30 * time.Second,
		MaxDeliver: -1, // a dead letter must never be dropped
	}, r.process)
}

func (r *DeadLetterRecorder) process(ctx context.Context, msg jetstream.Msg, meta *jetstream.MsgMetadata) {
	log := r.log.With("stream_sequence", meta.Sequence.Stream)
	failed, err := r.read(ctx, msg)
	if errors.Is(err, errUnreadable) {
		log.ErrorContext(ctx, "discarded unreadable dead letter", "error", err)
		settle(ctx, log, msg.Term)
		return
	}
	if err == nil {
		err = r.store(ctx, failed)
	}
	if err != nil {
		log.ErrorContext(ctx, "could not record dead letter", "error", err)
		settle(ctx, log, func() error { return msg.NakWithDelay(recorderRetryDelay) })
		return
	}
	settle(ctx, log, msg.Ack)
}

// read returns the failure that a consumer published, or builds it from the
// server's advisory about a consumer that stopped responding.
func (r *DeadLetterRecorder) read(ctx context.Context, msg jetstream.Msg) (failure, error) {
	if !strings.HasPrefix(msg.Subject(), messaging.AdvisorySubjectPrefix) {
		var failed failure
		if err := json.Unmarshal(msg.Data(), &failed); err != nil {
			return failure{}, fmt.Errorf("%w: %w", errUnreadable, err)
		}
		return failed, nil
	}
	var advisory struct {
		Consumer   string `json:"consumer"`
		Sequence   uint64 `json:"stream_seq"`
		Deliveries int    `json:"deliveries"`
	}
	if err := json.Unmarshal(msg.Data(), &advisory); err != nil {
		return failure{}, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	stream, err := r.js.Stream(ctx, messaging.EventStream)
	if err != nil {
		return failure{}, err
	}
	original, err := stream.GetMsg(ctx, advisory.Sequence)
	if errors.Is(err, jetstream.ErrMsgNotFound) {
		return failure{}, fmt.Errorf("%w: event message %d has expired", errUnreadable, advisory.Sequence)
	}
	if err != nil {
		return failure{}, err
	}
	event, err := eventwire.Decode(original.Data)
	if err != nil {
		return failure{}, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	return newFailure(advisory.Consumer, event, advisory.Sequence, advisory.Deliveries,
		"consumer stopped responding during its last delivery"), nil
}

// store ignores a failure that is already recorded, and one of a consumer that
// processed the event but crashed before it could say so.
func (r *DeadLetterRecorder) store(ctx context.Context, f failure) error {
	return r.transactor.WithTenant(ctx, f.TenantID, func(ctx context.Context) error {
		tx, err := txctx.FromContext(ctx)
		if err != nil {
			return err
		}
		return tx.Exec(`
			INSERT INTO dead_letters (id, event_id, tenant_id, source, consumer, reason, attempts)
			SELECT @ID, @EventID, @TenantID, 'consumer', @Consumer, @Reason, @Attempts
			WHERE NOT EXISTS (SELECT 1 FROM processed_events WHERE consumer = @Consumer AND event_id = @EventID)
			ON CONFLICT DO NOTHING`, f).Error
	})
}
