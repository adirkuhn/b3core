package relay_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/adirkuhn/b3core/infrastructure/messaging"
	"github.com/adirkuhn/b3core/infrastructure/messaging/natstest"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
	"github.com/adirkuhn/b3core/infrastructure/relay"
	"github.com/adirkuhn/b3core/infrastructure/testenv"
	"github.com/adirkuhn/b3core/internal/eventwire"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}

type publisherFunc func(ctx context.Context, event eventwire.Envelope) error

func (f publisherFunc) Publish(ctx context.Context, event eventwire.Envelope) error {
	return f(ctx, event)
}

func newRelay(t *testing.T, publisher relay.Publisher) *relay.Relay {
	t.Helper()
	return relay.New(testenv.OpenDB(t, pgtest.RelayRole), publisher, slog.New(slog.DiscardHandler))
}

func newBus(t *testing.T) (*messaging.Publisher, jetstream.Stream) {
	t.Helper()
	js := testenv.JetStream(t)
	stream, err := js.Stream(t.Context(), messaging.EventStream)
	if err != nil {
		t.Fatal(err)
	}
	return messaging.NewPublisher(js, time.Second), stream
}

func messages(t *testing.T, stream jetstream.Stream) uint64 {
	t.Helper()
	info, err := stream.Info(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return info.State.Msgs
}

func runOnce(t *testing.T, r *relay.Relay, want int) {
	t.Helper()
	if n, err := r.RunOnce(t.Context()); n != want || err != nil {
		t.Fatalf("RunOnce() = %d, %v, want %d, nil", n, err, want)
	}
}

func TestRelayPublishesCompleteEnvelopes(t *testing.T) {
	tenants := testenv.Enqueue(t, 1)
	var got []eventwire.Envelope
	r := newRelay(t, publisherFunc(func(_ context.Context, e eventwire.Envelope) error {
		got = append(got, e)
		return nil
	}))

	runOnce(t, r, 1)
	runOnce(t, r, 0)

	if len(got) != 1 {
		t.Fatalf("published %d events, want 1", len(got))
	}
	e := got[0]
	if e.Type != "tenancy.tenant.created" || e.TenantID != tenants[0] || e.SchemaVersion != 1 ||
		e.URI != "urn:b3lab:event:"+e.EventID.String() || e.EntityURI != "urn:b3lab:tenant:"+tenants[0].String() ||
		e.ActorURI != "urn:b3lab:system" || e.CorrelationID == uuid.Nil || e.CausationID.Valid ||
		e.OccurredAt.IsZero() || string(e.Payload) != `{"tenant_id": "`+tenants[0].String()+`"}` {
		t.Errorf("envelope = %+v, payload = %s", e, e.Payload)
	}
	if n := testenv.Count(t, "SELECT count(*) FROM outbox WHERE status = 'published' AND attempts = 1"); n != 1 {
		t.Errorf("published rows = %d, want 1", n)
	}
}

func TestCrashAfterPublishingCausesNoDuplicate(t *testing.T) {
	testenv.Enqueue(t, 1)
	bus, stream := newBus(t)
	crashing := newRelay(t, publisherFunc(func(ctx context.Context, e eventwire.Envelope) error {
		if err := bus.Publish(ctx, e); err != nil {
			t.Error(err)
		}
		panic("crash")
	}))
	func() {
		defer func() { _ = recover() }()
		_, _ = crashing.RunOnce(t.Context())
	}()
	if n := testenv.Count(t, "SELECT count(*) FROM outbox WHERE status = 'pending'"); n != 1 {
		t.Fatalf("pending rows after crash = %d, want 1", n)
	}

	runOnce(t, newRelay(t, bus), 1)
	if n := messages(t, stream); n != 1 {
		t.Errorf("messages = %d, want 1", n)
	}
}

func TestTwoRelaysPublishEachEventOnce(t *testing.T) {
	const total = relay.BatchSize + 50
	testenv.Enqueue(t, total)
	var mu sync.Mutex
	seen := map[uuid.UUID]int{}
	publisher := publisherFunc(func(_ context.Context, e eventwire.Envelope) error {
		time.Sleep(time.Millisecond) // keeps both transactions open together
		mu.Lock()
		defer mu.Unlock()
		seen[e.EventID]++
		return nil
	})

	var wg sync.WaitGroup
	for range 2 {
		r := newRelay(t, publisher)
		wg.Go(func() {
			if n, err := r.RunOnce(t.Context()); n == 0 || err != nil {
				t.Errorf("RunOnce() = %d, %v, want some events", n, err)
			}
		})
	}
	wg.Wait()

	if len(seen) != total {
		t.Errorf("published %d events, want %d", len(seen), total)
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("event %s published %d times", id, n)
		}
	}
}

func TestOutageLosesNothingAndCostsNoAttempts(t *testing.T) {
	testenv.Enqueue(t, 3)
	bus, stream := newBus(t)
	r := newRelay(t, bus)

	resume := natstest.Pause(t)
	if n, err := r.RunOnce(t.Context()); n != 0 || err == nil || errors.Is(err, messaging.ErrRejected) {
		t.Errorf("RunOnce() during outage = %d, %v, want 0 and an outage", n, err)
	}
	if n := testenv.Count(t, "SELECT count(*) FROM outbox WHERE status = 'pending' AND attempts = 0"); n != 3 {
		t.Errorf("untouched rows = %d, want 3", n)
	}
	resume()

	runOnce(t, r, 3)
	if n := messages(t, stream); n != 3 {
		t.Errorf("messages = %d, want 3", n)
	}
}

func TestOutageKeepsEarlierProgress(t *testing.T) {
	testenv.Enqueue(t, 3)
	calls := 0
	r := newRelay(t, publisherFunc(func(context.Context, eventwire.Envelope) error {
		calls++
		if calls > 1 {
			return errors.New("server gone")
		}
		return nil
	}))
	if n, err := r.RunOnce(t.Context()); n != 1 || err == nil {
		t.Errorf("RunOnce() = %d, %v, want 1 and an outage", n, err)
	}
	if calls != 2 {
		t.Errorf("publish calls = %d, want 2: the batch must stop at the outage", calls)
	}
	if n := testenv.Count(t, "SELECT count(*) FROM outbox WHERE status = 'published'"); n != 1 {
		t.Errorf("published rows = %d, want 1", n)
	}
}

func TestRejectedEventBacksOffThenDies(t *testing.T) {
	tenants := testenv.Enqueue(t, 1)
	r := newRelay(t, publisherFunc(func(context.Context, eventwire.Envelope) error {
		return fmt.Errorf("too large: %w", messaging.ErrRejected)
	}))

	runOnce(t, r, 1)
	if n := testenv.Count(t, `SELECT count(*) FROM outbox WHERE status = 'pending' AND attempts = 1
		AND next_attempt_at > now() AND last_error LIKE 'too large%'`); n != 1 {
		t.Error("the event was not scheduled for a later attempt")
	}
	runOnce(t, r, 0)

	if _, err := pgtest.ConnectAsAdmin(t).Exec(t.Context(),
		"UPDATE outbox SET attempts = $1, next_attempt_at = now()", relay.MaxAttempts-1); err != nil {
		t.Fatal(err)
	}
	runOnce(t, r, 1)
	if n := testenv.Count(t, "SELECT count(*) FROM outbox WHERE status = 'dead' AND attempts = $1", relay.MaxAttempts); n != 1 {
		t.Error("the event is not dead")
	}
	if n := testenv.Count(t, `SELECT count(*) FROM dead_letters WHERE tenant_id = $1::uuid AND source = 'relay'
		AND status = 'open' AND attempts = $2 AND reason LIKE 'too large%'`, tenants[0].String(), relay.MaxAttempts); n != 1 {
		t.Errorf("dead letters = %d, want 1", n)
	}
	runOnce(t, r, 0)
}

func TestRunPublishesUntilCancelled(t *testing.T) {
	testenv.Enqueue(t, 1)
	ctx, cancel := context.WithCancel(t.Context())
	published := make(chan struct{}, 1)
	r := newRelay(t, publisherFunc(func(context.Context, eventwire.Envelope) error {
		published <- struct{}{}
		return nil
	}))
	stopped := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(stopped)
	}()
	select {
	case <-published:
	case <-time.After(5 * time.Second):
		t.Error("nothing was published")
	}
	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Error("Run() did not stop")
	}
}
