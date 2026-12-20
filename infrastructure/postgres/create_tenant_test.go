package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	app "github.com/adirkuhn/b3core/application/tenancy"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/tenancy"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
	"github.com/adirkuhn/b3core/internal/eventrecord"
	"github.com/adirkuhn/b3core/internal/txctx"
)

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// failAfter records the event and then reports a failure.
type failAfter struct{ err error }

func (f failAfter) Record(ctx context.Context, event events.Event) error {
	return errors.Join(eventrecord.Recorder{}.Record(ctx, event), f.err)
}

func openApp(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gormpostgres.Open(pgtest.RoleDSN(t, pgtest.AppRole)), &gorm.Config{Logger: logger.Discard})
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

func createTenant(t *testing.T, recorder events.Recorder, correlation uuid.UUID) (app.CreateTenantOutput, error) {
	t.Helper()
	uc := app.NewCreateTenant(postgres.NewTransactor(openApp(t)), postgres.TenantRepository{}, recorder, systemClock{})
	return uc.Execute(t.Context(), app.CreateTenantInput{
		Name:   "Acme",
		Origin: events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: correlation},
	})
}

func TestTenantAndEventCommitTogether(t *testing.T) {
	correlation := uuid.New()
	created, err := createTenant(t, eventrecord.Recorder{}, correlation)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	var name, eventType, entityURI, status string
	var payload []byte
	err = pgtest.ConnectAsAdmin(t).QueryRow(t.Context(), `
		SELECT t.name, e.type, e.entity_uri, e.payload, o.status
		FROM tenants t
		JOIN domain_events e ON e.tenant_id = t.id
		JOIN outbox o ON o.event_id = e.event_id
		WHERE t.id = $1::uuid AND e.correlation_id = $2::uuid AND e.causation_id IS NULL`,
		created.ID.String(), correlation.String()).Scan(&name, &eventType, &entityURI, &payload, &status)
	if err != nil {
		t.Fatalf("stored rows: %v", err)
	}
	if name != "Acme" || eventType != "tenancy.tenant.created" || entityURI != created.URI || status != "pending" {
		t.Errorf("stored name=%q type=%q entity=%q status=%q", name, eventType, entityURI, status)
	}
	var got events.TenantCreatedPayload
	if err := json.Unmarshal(payload, &got); err != nil || got.TenantID != created.ID {
		t.Errorf("payload = %s, %v", payload, err)
	}
}

func TestTenantAndEventRollBackTogether(t *testing.T) {
	correlation := uuid.New()
	failure := errors.New("failed after recording")
	if _, err := createTenant(t, failAfter{failure}, correlation); !errors.Is(err, failure) {
		t.Fatalf("Execute() error = %v, want %v", err, failure)
	}
	n := count(t, pgtest.ConnectAsAdmin(t),
		"SELECT count(*) FROM domain_events WHERE correlation_id = $1::uuid", correlation.String())
	if n != 0 {
		t.Errorf("events left after rollback = %d, want 0", n)
	}
}

func TestAdaptersNeedATransaction(t *testing.T) {
	if err := (postgres.TenantRepository{}).Create(t.Context(), tenancy.Tenant{}); !errors.Is(err, txctx.ErrNoTransaction) {
		t.Errorf("Create() error = %v, want ErrNoTransaction", err)
	}
	if err := (eventrecord.Recorder{}).Record(t.Context(), events.Event{}); !errors.Is(err, txctx.ErrNoTransaction) {
		t.Errorf("Record() error = %v, want ErrNoTransaction", err)
	}
}
