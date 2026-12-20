// Package messaging contains the NATS JetStream adapters.
package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/adirkuhn/b3core/internal/eventwire"
)

const (
	// EventStream is the JetStream stream that stores all events.
	EventStream = "B3LAB_EVENTS"
	// DeadLetterStream stores failed deliveries until they are in the database.
	DeadLetterStream = "B3LAB_DLQ"
	// DeadLetterSubjectPrefix precedes the consumer name.
	DeadLetterSubjectPrefix = "b3lab.dlq."
	// AdvisorySubjectPrefix precedes the consumer name when the server reports
	// that it gave up on a message.
	AdvisorySubjectPrefix = "$JS.EVENT.ADVISORY.CONSUMER.MAX_DELIVERIES." + EventStream + "."

	retention       = 30 * 24 * time.Hour
	duplicateWindow = 10 * time.Minute
)

// ErrRejected means that the server is available but refuses this message, so
// sending it again is unlikely to help.
var ErrRejected = errors.New("messaging: message rejected")

// Connect opens a connection that keeps reconnecting. It does not buffer
// messages while disconnected, because the outbox already keeps them.
func Connect(address, name string) (*nats.Conn, error) {
	if _, err := url.Parse(address); err != nil {
		// The cause can quote a part of the password.
		return nil, errors.New("messaging: the NATS URL is invalid")
	}
	return nats.Connect(address, nats.Name(name), nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(-1), nats.ReconnectBufSize(-1))
}

// EnsureStreams creates or updates all streams. The dead letter stream also
// keeps the server's advisories, so none is lost while the worker is down.
func EnsureStreams(ctx context.Context, js jetstream.JetStream) error {
	for name, subjects := range map[string][]string{
		EventStream:      {eventwire.SubjectPrefix + ">"},
		DeadLetterStream: {DeadLetterSubjectPrefix + ">", AdvisorySubjectPrefix + ">"},
	} {
		_, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
			Name: name, Subjects: subjects, Storage: jetstream.FileStorage,
			MaxAge: retention, Duplicates: duplicateWindow,
		})
		if err != nil {
			return fmt.Errorf("stream %s: %w", name, err)
		}
	}
	return nil
}

// Publisher sends events to JetStream.
type Publisher struct {
	js      jetstream.JetStream
	timeout time.Duration
}

// NewPublisher returns a publisher that waits up to timeout for the server to
// confirm a message.
func NewPublisher(js jetstream.JetStream, timeout time.Duration) *Publisher {
	return &Publisher{js: js, timeout: timeout}
}

// Publish sends an event and waits until it is stored. It returns ErrRejected
// when the problem is the message and any other error when it is the server.
func (p *Publisher) Publish(ctx context.Context, event eventwire.Envelope) error {
	return p.PublishAs(ctx, event, event.EventID.String())
}

// PublishAs is Publish with another message ID. The server drops a message
// whose ID it has seen recently.
func (p *Publisher) PublishAs(ctx context.Context, event eventwire.Envelope, messageID string) error {
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("%w: encode: %w", ErrRejected, err)
	}
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	_, err = p.js.PublishMsg(ctx, &nats.Msg{Subject: event.Subject(), Data: data},
		jetstream.WithMsgID(messageID))
	if isRejection(err) {
		return fmt.Errorf("%w: %w", ErrRejected, err)
	}
	return err
}

func isRejection(err error) bool {
	var apiErr *jetstream.APIError
	return errors.Is(err, nats.ErrMaxPayload) ||
		errors.As(err, &apiErr) && apiErr.Code == http.StatusBadRequest
}
