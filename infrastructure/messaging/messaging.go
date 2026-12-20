// Package messaging contains the NATS JetStream adapters.
package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/adirkuhn/b3core/internal/eventwire"
)

// EventStream is the JetStream stream that stores all events.
const EventStream = "B3LAB_EVENTS"

// ErrRejected means that the server is available but refuses this message, so
// sending it again is unlikely to help.
var ErrRejected = errors.New("messaging: message rejected")

// Connect opens a connection that keeps reconnecting. It does not buffer
// messages while disconnected, because the outbox already keeps them.
func Connect(url, name string) (*nats.Conn, error) {
	return nats.Connect(url, nats.Name(name), nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(-1), nats.ReconnectBufSize(-1))
}

// EnsureStream creates or updates the event stream.
func EnsureStream(ctx context.Context, js jetstream.JetStream) error {
	_, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:       EventStream,
		Subjects:   []string{eventwire.SubjectPrefix + ">"},
		Storage:    jetstream.FileStorage,
		MaxAge:     30 * 24 * time.Hour,
		Duplicates: 10 * time.Minute,
	})
	return err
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
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("%w: encode: %w", ErrRejected, err)
	}
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	_, err = p.js.PublishMsg(ctx, &nats.Msg{Subject: event.Subject(), Data: data},
		jetstream.WithMsgID(event.EventID.String()))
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
