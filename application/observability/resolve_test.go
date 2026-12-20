package observability_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/observability"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/observability"
)

var (
	errFailed = errors.New("storage failed")
	now       = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	origin    = events.Origin{ActorURI: "urn:b3lab:user:x", CorrelationID: uuid.New()}
)

type fakes struct {
	stored             observability.DeadLetter
	saveErr, recordErr error
	tenant             uuid.UUID
	saved              []observability.DeadLetter
	recorded           []events.Event
}

func (f *fakes) WithTenant(ctx context.Context, id uuid.UUID, fn func(context.Context) error) error {
	f.tenant = id
	return fn(ctx)
}

func (f *fakes) FindForUpdate(_ context.Context, id uuid.UUID) (observability.DeadLetter, error) {
	if id != f.stored.ID {
		return observability.DeadLetter{}, observability.ErrDeadLetterNotFound
	}
	return f.stored, nil
}

func (f *fakes) SaveResolution(_ context.Context, d observability.DeadLetter) error {
	f.saved = append(f.saved, d)
	return f.saveErr
}

func (f *fakes) Record(_ context.Context, event events.Event) error {
	f.recorded = append(f.recorded, event)
	return f.recordErr
}

func (f *fakes) Now() time.Time { return now }

type useCase interface {
	Execute(ctx context.Context, input app.DeadLetterInput) error
}

// cases maps the resulting status to the use case that leads to it.
func cases(f *fakes) map[observability.Status]useCase {
	return map[observability.Status]useCase{
		observability.StatusRetried:  app.NewRetryDeadLetter(f, f, f, f),
		observability.StatusArchived: app.NewArchiveDeadLetter(f, f, f, f),
	}
}

func openDeadLetter() observability.DeadLetter {
	return observability.DeadLetter{
		ID: uuid.New(), TenantID: uuid.New(), EventID: uuid.New(), Status: observability.StatusOpen,
	}
}

func inputFor(d observability.DeadLetter) app.DeadLetterInput {
	return app.DeadLetterInput{TenantID: d.TenantID, DeadLetterID: d.ID, Origin: origin}
}

func TestResolveDeadLetter(t *testing.T) {
	for status := range cases(&fakes{}) {
		t.Run(string(status), func(t *testing.T) {
			f := &fakes{stored: openDeadLetter()}
			if err := cases(f)[status].Execute(t.Context(), inputFor(f.stored)); err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if f.tenant != f.stored.TenantID {
				t.Errorf("ran for tenant %v, want %v", f.tenant, f.stored.TenantID)
			}
			if len(f.saved) != 1 || f.saved[0].Status != status || !f.saved[0].ResolvedAt.Equal(now) {
				t.Errorf("saved = %+v", f.saved)
			}
			if len(f.recorded) != 1 {
				t.Fatalf("recorded %d events, want 1", len(f.recorded))
			}
			e := f.recorded[0]
			want := events.DeadLetterPayload{DeadLetterID: f.stored.ID, EventID: f.stored.EventID}
			if e.Type != "observability.dead_letter."+string(status) || e.TenantID != f.stored.TenantID ||
				e.Payload != want || e.Origin != origin {
				t.Errorf("event = %+v", e)
			}
		})
	}
}

func TestResolveDeadLetterFailures(t *testing.T) {
	for status := range cases(&fakes{}) {
		for name, tt := range map[string]struct {
			prepare func(*fakes, *app.DeadLetterInput)
			want    error
		}{
			"unknown":          {func(_ *fakes, in *app.DeadLetterInput) { in.DeadLetterID = uuid.New() }, observability.ErrDeadLetterNotFound},
			"already resolved": {func(f *fakes, _ *app.DeadLetterInput) { f.stored.Status = observability.StatusArchived }, observability.ErrAlreadyResolved},
			"no origin":        {func(_ *fakes, in *app.DeadLetterInput) { in.Origin = events.Origin{} }, events.ErrInvalidOrigin},
			"save":             {func(f *fakes, _ *app.DeadLetterInput) { f.saveErr = errFailed }, errFailed},
			"record":           {func(f *fakes, _ *app.DeadLetterInput) { f.recordErr = errFailed }, errFailed},
		} {
			t.Run(string(status)+" "+name, func(t *testing.T) {
				f := &fakes{stored: openDeadLetter()}
				input := inputFor(f.stored)
				tt.prepare(f, &input)
				if err := cases(f)[status].Execute(t.Context(), input); !errors.Is(err, tt.want) {
					t.Errorf("error = %v, want %v", err, tt.want)
				}
			})
		}
	}
}
