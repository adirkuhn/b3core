// Package testenv sets up integration tests that need both PostgreSQL and NATS.
// Only tests may import it.
package testenv

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go/jetstream"
	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/application/tenancy"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/infrastructure/messaging"
	"github.com/adirkuhn/b3core/infrastructure/messaging/natstest"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
	"github.com/adirkuhn/b3core/internal/eventrecord"
)

// SystemClock implements application.Clock.
type SystemClock struct{}

// Now returns the current time.
func (SystemClock) Now() time.Time { return time.Now() }

type suite func() int

func (s suite) Run() int { return s() }

// Run starts both servers and runs the tests of one package.
func Run(m *testing.M) int {
	return pgtest.Run(suite(func() int { return natstest.Run(m) }))
}

// OpenDB connects as a database role.
func OpenDB(t *testing.T, role string) *gorm.DB {
	t.Helper()
	db, err := postgres.Open(pgtest.RoleDSN(t, role))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	return db
}

// JetStream connects to NATS and empties all streams.
func JetStream(t *testing.T) jetstream.JetStream {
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
	for _, stream := range []string{messaging.EventStream, messaging.DeadLetterStream} {
		_ = js.DeleteStream(t.Context(), stream)
	}
	if err := messaging.EnsureStreams(t.Context(), js); err != nil {
		t.Fatal(err)
	}
	return js
}

// Enqueue empties the outbox, creates n tenants and returns their IDs. Each
// leaves one tenancy.tenant.created event in the outbox.
func Enqueue(t *testing.T, n int) []uuid.UUID {
	t.Helper()
	if _, err := pgtest.ConnectAsAdmin(t).Exec(t.Context(), "DELETE FROM outbox"); err != nil {
		t.Fatal(err)
	}
	create := tenancy.NewCreateTenant(postgres.NewTransactor(OpenDB(t, pgtest.AppRole)),
		postgres.TenantRepository{}, eventrecord.Recorder{}, SystemClock{})
	tenants := make([]uuid.UUID, n)
	for i := range tenants {
		out, err := create.Execute(t.Context(), tenancy.CreateTenantInput{
			Name:   fmt.Sprintf("Tenant %d", i),
			Origin: events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()},
		})
		if err != nil {
			t.Fatal(err)
		}
		tenants[i] = out.ID
	}
	return tenants
}

// Count runs a counting query as the superuser.
func Count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pgtest.ConnectAsAdmin(t).QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
