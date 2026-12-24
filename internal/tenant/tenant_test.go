package tenant_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
	"github.com/adirkuhn/b3core/internal/tenant"
	"github.com/adirkuhn/b3core/internal/txctx"
)

func TestMain(m *testing.M) {
	os.Exit(pgtest.Run(m))
}

var errFailed = errors.New("use case failed")

// openApp connects as the app role through a single pooled connection, so every
// transaction reuses the connection of the previous one.
func openApp(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.Open(pgtest.RoleDSN(t, pgtest.AppRole)),
		&gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	return db
}

func insertTenant(ctx context.Context, id uuid.UUID) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	return tx.Exec("INSERT INTO tenants (id, name) VALUES (?, 'Test tenant')", id).Error
}

func rename(ctx context.Context, name string) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	return tx.Exec("SELECT set_config('test.name', ?, true)", name).Error
}

func currentName(t *testing.T, ctx context.Context) string {
	t.Helper()
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err := tx.Raw("SELECT current_setting('test.name', true)").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	return name
}

// stored reports whether the tenant was committed, as seen by the superuser.
func stored(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	var exists bool
	err := pgtest.ConnectAsAdmin(t).QueryRow(t.Context(),
		"SELECT EXISTS (SELECT 1 FROM tenants WHERE id = $1::uuid)", id.String()).Scan(&exists)
	if err != nil {
		t.Fatal(err)
	}
	return exists
}

func TestWithTenantCommits(t *testing.T) {
	id := uuid.New()
	err := tenant.WithTenant(t.Context(), openApp(t), id, func(ctx context.Context) error {
		return insertTenant(ctx, id)
	})
	if err != nil {
		t.Fatalf("WithTenant() error = %v", err)
	}
	if !stored(t, id) {
		t.Error("row was not committed")
	}
}

func TestWithTenantRollsBackOnError(t *testing.T) {
	id := uuid.New()
	err := tenant.WithTenant(t.Context(), openApp(t), id, func(ctx context.Context) error {
		return errors.Join(insertTenant(ctx, id), errFailed)
	})
	if !errors.Is(err, errFailed) || errors.Is(err, txctx.ErrNoTransaction) {
		t.Errorf("WithTenant() error = %v, want only %v", err, errFailed)
	}
	if stored(t, id) {
		t.Error("row was committed")
	}
}

func TestWithTenantRollsBackOnPanic(t *testing.T) {
	id := uuid.New()
	db := openApp(t)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()
		_ = tenant.WithTenant(t.Context(), db, id, func(ctx context.Context) error {
			if err := insertTenant(ctx, id); err != nil {
				t.Error(err)
			}
			panic("boom")
		})
	}()
	if stored(t, id) {
		t.Error("row was committed")
	}
	// The only pooled connection must be usable again.
	if err := db.Exec("SELECT 1").Error; err != nil {
		t.Errorf("connection after panic: %v", err)
	}
}

func TestWithTenantBlocksOtherTenants(t *testing.T) {
	other := uuid.New()
	err := tenant.WithTenant(t.Context(), openApp(t), uuid.New(), func(ctx context.Context) error {
		return insertTenant(ctx, other)
	})
	if err == nil || errors.Is(err, txctx.ErrNoTransaction) {
		t.Errorf("WithTenant() error = %v, want an RLS violation", err)
	}
	if stored(t, other) {
		t.Error("row of another tenant was committed")
	}
}

func TestTenantDoesNotLeakToTheNextUser(t *testing.T) {
	id := uuid.New()
	db := openApp(t)
	err := tenant.WithTenant(t.Context(), db, id, func(ctx context.Context) error {
		return insertTenant(ctx, id)
	})
	if err != nil {
		t.Fatal(err)
	}
	var visible int64
	if err := db.Raw("SELECT count(*) FROM tenants").Scan(&visible).Error; err != nil {
		t.Fatal(err)
	}
	if visible != 0 {
		t.Errorf("rows visible on the reused connection = %d, want 0", visible)
	}
}

func TestWithTenantRejectsMissingTenant(t *testing.T) {
	called := false
	err := tenant.WithTenant(t.Context(), openApp(t), uuid.Nil, func(context.Context) error {
		called = true
		return nil
	})
	if !errors.Is(err, tenant.ErrMissingTenant) || called {
		t.Errorf("error = %v, called = %v, want ErrMissingTenant without a call", err, called)
	}
}

func TestNestedCallJoinsTheTransaction(t *testing.T) {
	id := uuid.New()
	db := openApp(t)
	err := tenant.WithTenant(t.Context(), db, id, func(ctx context.Context) error {
		err := tenant.WithTenant(ctx, db, id, func(ctx context.Context) error {
			return insertTenant(ctx, id)
		})
		return errors.Join(err, errFailed)
	})
	if !errors.Is(err, errFailed) || errors.Is(err, txctx.ErrNoTransaction) {
		t.Errorf("WithTenant() error = %v, want only %v", err, errFailed)
	}
	if stored(t, id) {
		t.Error("nested work was committed although the outer call failed")
	}
}

func TestNestedFailureUndoesOnlyItsOwnWork(t *testing.T) {
	id := uuid.New()
	db := openApp(t)
	err := tenant.WithTenant(t.Context(), db, id, func(ctx context.Context) error {
		if err := rename(ctx, "outer"); err != nil {
			return err
		}
		err := tenant.WithTenant(ctx, db, id, func(ctx context.Context) error {
			return errors.Join(rename(ctx, "inner"), errFailed)
		})
		if !errors.Is(err, errFailed) {
			t.Errorf("nested error = %v, want %v", err, errFailed)
		}
		if got := currentName(t, ctx); got != "outer" {
			t.Errorf("value after nested failure = %q, want outer", got)
		}
		return nil
	})
	if err != nil {
		t.Errorf("WithTenant() error = %v", err)
	}
}

func TestNestedCallCannotSwitchTenant(t *testing.T) {
	db := openApp(t)
	called := false
	err := tenant.WithTenant(t.Context(), db, uuid.New(), func(ctx context.Context) error {
		return tenant.WithTenant(ctx, db, uuid.New(), func(context.Context) error {
			called = true
			return nil
		})
	})
	if !errors.Is(err, tenant.ErrTenantMismatch) || called {
		t.Errorf("error = %v, called = %v, want ErrTenantMismatch without a call", err, called)
	}
}

func TestTransactionFollowsContextCancellation(t *testing.T) {
	err := tenant.WithTenant(t.Context(), openApp(t), uuid.New(), func(ctx context.Context) error {
		ctx, cancel := context.WithCancel(ctx)
		cancel()
		return rename(ctx, "late")
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("WithTenant() error = %v, want context.Canceled", err)
	}
}

// A detached context leaves the transaction behind, so that a consumer of an
// event of one tenant can open transactions of others.
func TestDetachedLeavesTheTransaction(t *testing.T) {
	db := openApp(t)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(2) // the second transaction needs its own connection
	err = tenant.WithTenant(t.Context(), db, uuid.New(), func(ctx context.Context) error {
		detached := tenant.Detached(ctx)
		if _, err := txctx.FromContext(detached); !errors.Is(err, txctx.ErrNoTransaction) {
			t.Errorf("FromContext() = %v", err)
		}
		return tenant.WithTenant(detached, db, uuid.New(), func(ctx context.Context) error {
			_, err := txctx.FromContext(ctx)
			return err
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}
