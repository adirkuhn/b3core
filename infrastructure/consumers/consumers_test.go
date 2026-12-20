package consumers_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/adirkuhn/b3core/application/observability"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/infrastructure/consumers"
	"github.com/adirkuhn/b3core/infrastructure/messaging"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
	"github.com/adirkuhn/b3core/infrastructure/relay"
	"github.com/adirkuhn/b3core/infrastructure/testenv"
	"github.com/adirkuhn/b3core/internal/eventrecord"
	"github.com/adirkuhn/b3core/internal/eventwire"
)

const eventType = "tenancy.tenant.created"

var (
	discard = slog.New(slog.DiscardHandler)
	policy  = consumers.Policy{AckWait: time.Second, RetryDelays: []time.Duration{
		time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond}}
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}

// handler leaves one event per run as its effect, then calls after.
type handler struct {
	name  string
	calls atomic.Int32
	after func(call int32) error
}

func (h *handler) Name() string    { return h.name }
func (*handler) EventType() string { return eventType }

func (h *handler) Handle(ctx context.Context, e eventwire.Envelope) error {
	effect, err := events.NewDeadLetterArchived(e.TenantID, events.DeadLetterPayload{}, events.Origin{
		ActorURI: "urn:b3lab:consumer:" + h.name, CorrelationID: e.CorrelationID,
		CausationID: uuid.NullUUID{UUID: e.EventID, Valid: true},
	}, time.Now())
	if err != nil {
		return err
	}
	if err := (eventrecord.Recorder{}).Record(ctx, effect); err != nil {
		return err
	}
	call := h.calls.Add(1)
	if h.after != nil {
		return h.after(call)
	}
	return nil
}

func (h *handler) effects(t *testing.T, tenant uuid.UUID) int {
	t.Helper()
	return testenv.Count(t, "SELECT count(*) FROM domain_events WHERE tenant_id = $1::uuid AND actor_uri = $2",
		tenant.String(), "urn:b3lab:consumer:"+h.name)
}

type env struct {
	js         jetstream.JetStream
	transactor *postgres.Transactor
	publisher  *messaging.Publisher
	relay      *relay.Relay
	tenant     uuid.UUID
}

// newEnv returns an environment with one event waiting in the outbox.
func newEnv(t *testing.T) env {
	t.Helper()
	js := testenv.JetStream(t)
	publisher := messaging.NewPublisher(js, 5*time.Second)
	return env{
		js: js, publisher: publisher,
		transactor: postgres.NewTransactor(testenv.OpenDB(t, pgtest.AppRole)),
		relay:      relay.New(testenv.OpenDB(t, pgtest.RelayRole), publisher, discard),
		tenant:     testenv.Enqueue(t, 1)[0],
	}
}

func (e env) deliver(t *testing.T) {
	t.Helper()
	if n, err := e.relay.RunOnce(t.Context()); n == 0 || err != nil {
		t.Fatalf("relay = %d, %v, want events", n, err)
	}
}

// start runs fn in the background until the test ends.
func start(t *testing.T, fn func(context.Context)) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

func (e env) startHandlers(t *testing.T, handlers ...consumers.Handler) {
	t.Helper()
	runner := consumers.NewRunner(e.js, e.transactor, policy, discard)
	for _, h := range handlers {
		start(t, func(ctx context.Context) { runner.Run(ctx, h) })
	}
}

func (e env) startRecorder(t *testing.T) {
	t.Helper()
	start(t, consumers.NewDeadLetterRecorder(e.js, e.transactor, discard).Run)
}

func (e env) processed(t *testing.T, consumer string) int {
	t.Helper()
	return testenv.Count(t, "SELECT count(*) FROM processed_events WHERE tenant_id = $1::uuid AND consumer = $2",
		e.tenant.String(), consumer)
}

func (e env) deadLetters(t *testing.T, status string) int {
	t.Helper()
	return testenv.Count(t, "SELECT count(*) FROM dead_letters WHERE tenant_id = $1::uuid AND status = $2",
		e.tenant.String(), status)
}

func eventually(t *testing.T, what string, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if condition() {
			return
		}
	}
	t.Fatalf("timed out waiting: %s", what)
}

// idle waits until a consumer has no message left to deliver or acknowledge.
func (e env) idle(t *testing.T, stream, consumer string) {
	t.Helper()
	eventually(t, consumer+" is idle", func() bool {
		c, err := e.js.Consumer(t.Context(), stream, consumer)
		if err != nil {
			return false
		}
		info, err := c.Info(t.Context())
		return err == nil && info.NumPending == 0 && info.NumAckPending == 0
	})
}

func TestDuplicateDeliveryTakesEffectOnce(t *testing.T) {
	e := newEnv(t)
	first, second := &handler{name: "first"}, &handler{name: "second"}
	e.startHandlers(t, first, second)
	e.deliver(t)
	eventually(t, "both consumers ran", func() bool { return e.processed(t, "first")+e.processed(t, "second") == 2 })

	// The same event again, under an ID that the server does not know.
	stream, err := e.js.Stream(t.Context(), messaging.EventStream)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := stream.GetLastMsgForSubject(t.Context(), eventwire.SubjectPrefix+eventType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.js.Publish(t.Context(), msg.Subject, msg.Data); err != nil {
		t.Fatal(err)
	}
	for _, h := range []*handler{first, second} {
		e.idle(t, messaging.EventStream, h.name)
		if h.calls.Load() != 1 || h.effects(t, e.tenant) != 1 {
			t.Errorf("%s: calls = %d, effects = %d, want 1 and 1", h.name, h.calls.Load(), h.effects(t, e.tenant))
		}
	}
}

func TestFailedDeliveryIsRolledBackAndRepeated(t *testing.T) {
	for name, fail := range map[string]func() error{
		"error": func() error { return errors.New("temporary") },
		"panic": func() error { panic("temporary") },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			h := &handler{name: "flaky_" + name, after: func(call int32) error {
				if call == 1 {
					return fail()
				}
				return nil
			}}
			e.startHandlers(t, h)
			e.deliver(t)
			eventually(t, "the event is processed", func() bool { return e.processed(t, h.name) == 1 })
			if h.calls.Load() != 2 || h.effects(t, e.tenant) != 1 {
				t.Errorf("calls = %d, effects = %d, want 2 and 1", h.calls.Load(), h.effects(t, e.tenant))
			}
		})
	}
}

func TestPermanentFailureBecomesOneDeadLetter(t *testing.T) {
	e := newEnv(t)
	h := &handler{name: "broken", after: func(int32) error { return errors.New("bad \x00 input") }}
	e.startHandlers(t, h)
	e.startRecorder(t)
	e.deliver(t)
	eventually(t, "a dead letter", func() bool { return e.deadLetters(t, "open") > 0 })

	// Long enough for the server to report a message that was not settled.
	time.Sleep(policy.AckWait + 500*time.Millisecond)
	e.idle(t, messaging.DeadLetterStream, "dead_letter_recorder")
	if n := testenv.Count(t, `SELECT count(*) FROM dead_letters WHERE tenant_id = $1::uuid AND source = 'consumer'
		AND consumer = 'broken' AND attempts = 5 AND reason LIKE 'bad%input'`, e.tenant.String()); n != 1 {
		t.Errorf("matching dead letters = %d, want 1", n)
	}
	if n := e.deadLetters(t, "open"); n != 1 {
		t.Errorf("dead letters = %d, want 1", n)
	}
	if h.calls.Load() != 5 || h.effects(t, e.tenant) != 0 || e.processed(t, h.name) != 0 {
		t.Errorf("calls = %d, effects = %d, processed = %d, want 5, 0 and 0",
			h.calls.Load(), h.effects(t, e.tenant), e.processed(t, h.name))
	}
}

// takeAndCrash receives the only delivery of an event and never settles it.
func (e env) takeAndCrash(t *testing.T, consumer string) eventwire.Envelope {
	t.Helper()
	c, err := e.js.CreateConsumer(t.Context(), messaging.EventStream, jetstream.ConsumerConfig{
		Durable: consumer, AckPolicy: jetstream.AckExplicitPolicy, AckWait: 500 * time.Millisecond, MaxDeliver: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := c.Next(jetstream.FetchMaxWait(5 * time.Second))
	if err != nil {
		t.Fatal(err)
	}
	event, err := eventwire.Decode(msg.Data())
	if err != nil {
		t.Fatal(err)
	}
	// The server notices the missing settlement on the next request.
	_, _ = c.Next(jetstream.FetchMaxWait(time.Second))
	return event
}

func TestCrashOnLastDeliveryBecomesOneDeadLetter(t *testing.T) {
	e := newEnv(t)
	e.deliver(t)
	event := e.takeAndCrash(t, "crashed")
	// The recorder starts late: the advisory must survive its absence.
	e.startRecorder(t)
	eventually(t, "a dead letter", func() bool { return e.deadLetters(t, "open") == 1 })
	if n := testenv.Count(t, "SELECT count(*) FROM dead_letters WHERE consumer = 'crashed' AND event_id = $1::uuid",
		event.EventID.String()); n != 1 {
		t.Errorf("dead letters of the crashed consumer = %d, want 1", n)
	}
}

func TestCrashAfterCommitIsNotAFailure(t *testing.T) {
	e := newEnv(t)
	e.deliver(t)
	if _, err := pgtest.ConnectAsAdmin(t).Exec(t.Context(), `INSERT INTO processed_events (consumer, event_id, tenant_id)
		SELECT 'committed', event_id, tenant_id FROM domain_events WHERE tenant_id = $1::uuid`, e.tenant.String()); err != nil {
		t.Fatal(err)
	}
	e.takeAndCrash(t, "committed")
	e.startRecorder(t)
	eventually(t, "the advisory is handled", func() bool {
		c, err := e.js.Consumer(t.Context(), messaging.DeadLetterStream, "dead_letter_recorder")
		if err != nil {
			return false
		}
		info, err := c.Info(t.Context())
		return err == nil && info.AckFloor.Consumer == 1
	})
	if n := e.deadLetters(t, "open"); n != 0 {
		t.Errorf("dead letters = %d, want 0 for a processed event", n)
	}
}

func TestRetryReachesOnlyTheFailedConsumer(t *testing.T) {
	e := newEnv(t)
	var fixed atomic.Bool
	failing := &handler{name: "failing", after: func(int32) error {
		if fixed.Load() {
			return nil
		}
		return errors.New("bug")
	}}
	healthy := &handler{name: "healthy"}
	e.startHandlers(t, failing, healthy, consumers.NewDeadLetterRetrier(postgres.EventStore{}, e.publisher))
	e.startRecorder(t)
	e.deliver(t)
	eventually(t, "a dead letter", func() bool { return e.deadLetters(t, "open") == 1 })

	var id string
	if err := pgtest.ConnectAsAdmin(t).QueryRow(t.Context(),
		"SELECT id::text FROM dead_letters WHERE tenant_id = $1::uuid", e.tenant.String()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	fixed.Store(true)
	retry := observability.NewRetryDeadLetter(e.transactor, postgres.DeadLetterRepository{}, eventrecord.Recorder{}, testenv.SystemClock{})
	if err := retry.Execute(t.Context(), observability.DeadLetterInput{
		TenantID: e.tenant, DeadLetterID: uuid.MustParse(id),
		Origin: events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()},
	}); err != nil {
		t.Fatal(err)
	}
	e.deliver(t)
	eventually(t, "the failed consumer succeeds", func() bool { return e.processed(t, "failing") == 1 })

	e.idle(t, messaging.EventStream, "healthy")
	if healthy.calls.Load() != 1 || healthy.effects(t, e.tenant) != 1 {
		t.Errorf("healthy consumer ran %d times, want 1", healthy.calls.Load())
	}
	if e.deadLetters(t, "open") != 0 || e.deadLetters(t, "retried") != 1 {
		t.Errorf("open = %d, retried = %d, want 0 and 1", e.deadLetters(t, "open"), e.deadLetters(t, "retried"))
	}
}
