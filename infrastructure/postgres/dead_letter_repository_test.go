package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/observability"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestDeadLetterRepository(t *testing.T) {
	own, other := seed(t), seed(t)
	var id string
	if err := pgtest.ConnectAsAdmin(t).QueryRow(t.Context(),
		"SELECT id::text FROM dead_letters WHERE event_id = $1", own.event).Scan(&id); err != nil {
		t.Fatal(err)
	}
	transactor := postgres.NewTransactor(openApp(t))
	repository := postgres.DeadLetterRepository{}

	err := transactor.WithTenant(t.Context(), uuid.MustParse(own.tenant), func(ctx context.Context) error {
		got, err := repository.FindForUpdate(ctx, uuid.MustParse(id))
		if err != nil {
			return err
		}
		want := observability.DeadLetter{
			ID: uuid.MustParse(id), TenantID: uuid.MustParse(own.tenant),
			EventID: uuid.MustParse(own.event), Status: observability.StatusOpen,
		}
		if got != want {
			t.Errorf("FindForUpdate() = %+v, want %+v", got, want)
		}
		retried, err := got.Retry(time.Now())
		if err != nil {
			return err
		}
		return repository.SaveResolution(ctx, retried)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, pgtest.ConnectAsAdmin(t),
		"SELECT count(*) FROM dead_letters WHERE id = $1::uuid AND status = 'retried' AND resolved_at IS NOT NULL", id); n != 1 {
		t.Error("the resolution was not stored")
	}

	err = transactor.WithTenant(t.Context(), uuid.MustParse(other.tenant), func(ctx context.Context) error {
		_, err := repository.FindForUpdate(ctx, uuid.MustParse(id))
		return err
	})
	if !errors.Is(err, observability.ErrDeadLetterNotFound) {
		t.Errorf("error for another tenant = %v, want ErrDeadLetterNotFound", err)
	}
}
