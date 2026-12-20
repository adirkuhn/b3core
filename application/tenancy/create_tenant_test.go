package tenancy_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/tenancy"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/tenancy"
)

var (
	errFailed = errors.New("storage failed")
	now       = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	origin    = events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
)

type tenantKey struct{}

// fakes records what the use case did, and for which tenant transaction.
type fakes struct {
	createErr, recordErr error

	created  []tenancy.Tenant
	recorded []events.Event
	scopes   []any
}

func (f *fakes) WithTenant(ctx context.Context, id uuid.UUID, fn func(context.Context) error) error {
	return fn(context.WithValue(ctx, tenantKey{}, id))
}

func (f *fakes) Create(ctx context.Context, tenant tenancy.Tenant) error {
	f.created = append(f.created, tenant)
	f.scopes = append(f.scopes, ctx.Value(tenantKey{}))
	return f.createErr
}

func (f *fakes) Record(ctx context.Context, event events.Event) error {
	f.recorded = append(f.recorded, event)
	f.scopes = append(f.scopes, ctx.Value(tenantKey{}))
	return f.recordErr
}

func (f *fakes) Now() time.Time { return now }

func (f *fakes) execute(t *testing.T, input app.CreateTenantInput) (app.CreateTenantOutput, error) {
	t.Helper()
	return app.NewCreateTenant(f, f, f, f).Execute(t.Context(), input)
}

func TestCreateTenant(t *testing.T) {
	f := &fakes{}
	got, err := f.execute(t, app.CreateTenantInput{Name: " Acme ", Origin: origin})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if len(f.created) != 1 || len(f.recorded) != 1 {
		t.Fatalf("created %d tenants and recorded %d events, want 1 and 1", len(f.created), len(f.recorded))
	}
	tenant, event := f.created[0], f.recorded[0]
	if want := (tenancy.Tenant{ID: got.ID, Name: "Acme", CreatedAt: now}); tenant != want {
		t.Errorf("tenant = %+v, want %+v", tenant, want)
	}
	if got.URI != tenant.URI() {
		t.Errorf("URI = %q, want %q", got.URI, tenant.URI())
	}
	if event.Type != "tenancy.tenant.created" || event.TenantID != got.ID ||
		event.Origin != origin || !event.OccurredAt.Equal(now) {
		t.Errorf("event = %+v", event)
	}
	for _, scope := range f.scopes {
		if scope != got.ID {
			t.Errorf("ran in the transaction of %v, want %v", scope, got.ID)
		}
	}
}

func TestCreateTenantRejectsInvalidInput(t *testing.T) {
	for name, tt := range map[string]struct {
		input app.CreateTenantInput
		want  error
	}{
		"name":   {app.CreateTenantInput{Name: " ", Origin: origin}, tenancy.ErrInvalidName},
		"origin": {app.CreateTenantInput{Name: "Acme"}, events.ErrInvalidOrigin},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakes{}
			if _, err := f.execute(t, tt.input); !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
			if len(f.created)+len(f.recorded) != 0 {
				t.Error("invalid input reached the storage")
			}
		})
	}
}

func TestCreateTenantReportsStorageErrors(t *testing.T) {
	for name, f := range map[string]*fakes{
		"create": {createErr: errFailed},
		"record": {recordErr: errFailed},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := f.execute(t, app.CreateTenantInput{Name: "Acme", Origin: origin})
			if !errors.Is(err, errFailed) || got != (app.CreateTenantOutput{}) {
				t.Errorf("Execute() = %+v, %v, want no output and %v", got, err, errFailed)
			}
		})
	}
}

func TestCreateTenantWithGivenID(t *testing.T) {
	f := &fakes{}
	id := uuid.New()
	got, err := f.execute(t, app.CreateTenantInput{ID: id, Name: "Acme", Origin: origin})
	if err != nil || got.ID != id || f.created[0].ID != id || f.recorded[0].TenantID != id {
		t.Errorf("Execute() = %+v, %v, want ID %v", got, err, id)
	}
}
