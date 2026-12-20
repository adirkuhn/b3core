package messaging_test

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/adirkuhn/b3core/infrastructure/messaging"
	"github.com/adirkuhn/b3core/infrastructure/messaging/natstest"
	"github.com/adirkuhn/b3core/internal/eventwire"
)

func TestMain(m *testing.M) {
	os.Exit(natstest.Run(m))
}

func connect(t *testing.T) jetstream.JetStream {
	t.Helper()
	conn, err := messaging.Connect(natstest.URL, t.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	js, err := jetstream.New(conn)
	if err != nil {
		t.Fatal(err)
	}
	return js
}

// newStream returns an empty event stream.
func newStream(t *testing.T, js jetstream.JetStream) jetstream.Stream {
	t.Helper()
	_ = js.DeleteStream(t.Context(), messaging.EventStream)
	if err := messaging.EnsureStreams(t.Context(), js); err != nil {
		t.Fatal(err)
	}
	stream, err := js.Stream(t.Context(), messaging.EventStream)
	if err != nil {
		t.Fatal(err)
	}
	return stream
}

func newEnvelope(payload string) eventwire.Envelope {
	return eventwire.Envelope{
		EventID: uuid.New(), Type: "tenancy.tenant.created", SchemaVersion: 1,
		TenantID: uuid.New(), Payload: json.RawMessage(payload),
	}
}

func TestPublishStoresTheEnvelopeOnce(t *testing.T) {
	js := connect(t)
	stream := newStream(t, js)
	publisher := messaging.NewPublisher(js, 5*time.Second)
	event := newEnvelope(`{"a":1}`)

	for range 2 {
		if err := publisher.Publish(t.Context(), event); err != nil {
			t.Fatalf("Publish() error = %v", err)
		}
	}
	info, err := stream.Info(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if info.State.Msgs != 1 {
		t.Fatalf("stored messages = %d, want 1", info.State.Msgs)
	}
	msg, err := stream.GetLastMsgForSubject(t.Context(), "b3lab.events.tenancy.tenant.created")
	if err != nil {
		t.Fatal(err)
	}
	var got eventwire.Envelope
	if err := json.Unmarshal(msg.Data, &got); err != nil {
		t.Fatal(err)
	}
	if got.EventID != event.EventID || got.TenantID != event.TenantID || string(got.Payload) != `{"a":1}` {
		t.Errorf("envelope = %+v, want %+v", got, event)
	}
}

func TestPublishTellsRejectionFromOutage(t *testing.T) {
	js := connect(t)
	publisher := messaging.NewPublisher(js, 2*time.Second)

	t.Run("oversized message", func(t *testing.T) {
		newStream(t, js)
		err := publisher.Publish(t.Context(), newEnvelope(`"`+strings.Repeat("x", 2<<20)+`"`))
		if !errors.Is(err, messaging.ErrRejected) {
			t.Errorf("error = %v, want ErrRejected", err)
		}
	})
	t.Run("missing stream", func(t *testing.T) {
		_ = js.DeleteStream(t.Context(), messaging.EventStream)
		err := publisher.Publish(t.Context(), newEnvelope(`{}`))
		if err == nil || errors.Is(err, messaging.ErrRejected) {
			t.Errorf("error = %v, want an outage", err)
		}
	})
}
