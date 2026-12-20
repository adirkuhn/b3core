// Package relay publishes the events in the outbox to the message bus.
package relay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/infrastructure/messaging"
	"github.com/adirkuhn/b3core/internal/eventwire"
)

const (
	// MaxAttempts is how often the server may reject an event before it
	// becomes a dead letter.
	MaxAttempts = 10
	// BatchSize is how many events one transaction handles.
	BatchSize = 100

	pollInterval = time.Second
	outageDelay  = 5 * time.Second
	maxBackoff   = 5 * time.Minute
)

// Publisher sends an event to the message bus.
type Publisher interface {
	Publish(ctx context.Context, event eventwire.Envelope) error
}

// Relay moves events from the outbox to the message bus. Its connection must
// use the relay role, which can read the events of all tenants.
type Relay struct {
	db        *gorm.DB
	publisher Publisher
	log       *slog.Logger
}

// New returns a relay.
func New(db *gorm.DB, publisher Publisher, log *slog.Logger) *Relay {
	return &Relay{db: db, publisher: publisher, log: log}
}

// Run relays events until the context ends.
func (r *Relay) Run(ctx context.Context) {
	for {
		n, err := r.RunOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		var delay time.Duration
		switch {
		case err != nil:
			r.log.ErrorContext(ctx, "relay paused", "error", err, "retry_in", outageDelay)
			delay = outageDelay
		case n < BatchSize:
			delay = pollInterval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

// RunOnce handles one batch and returns how many events it handled. Several
// relays may run at the same time, because each skips the rows that another has
// locked.
//
// When the message bus is unavailable it stops, keeps the progress made so far
// and returns the error. The remaining events stay pending without losing an
// attempt.
func (r *Relay) RunOnce(ctx context.Context) (int, error) {
	handled := 0
	var outage error
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		batch, err := claim(tx)
		if err != nil {
			return err
		}
		for _, entry := range batch {
			err := r.publisher.Publish(ctx, entry.envelope())
			switch {
			case err == nil:
				err = markPublished(tx, entry)
			case errors.Is(err, messaging.ErrRejected):
				r.log.WarnContext(ctx, "event rejected", "event_id", entry.EventID, "attempt", entry.Attempts+1, "error", err)
				err = markRejected(tx, entry, err.Error())
			default:
				outage = fmt.Errorf("relay: publish: %w", err)
				return nil
			}
			if err != nil {
				return err
			}
			handled++
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("relay: outbox: %w", err)
	}
	return handled, outage
}

func backoff(attempts int) time.Duration {
	if attempts >= 9 { // 2^9 seconds already exceed the maximum
		return maxBackoff
	}
	return time.Second << attempts
}
