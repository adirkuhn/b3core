// Package tenant runs database work inside a tenant-scoped transaction.
package tenant

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/internal/txctx"
)

var (
	// ErrMissingTenant means that the tenant ID is empty.
	ErrMissingTenant = errors.New("tenant: missing tenant ID")
	// ErrTenantMismatch means that a nested call asked for another tenant.
	ErrTenantMismatch = errors.New("tenant: transaction belongs to another tenant")
)

type contextKey struct{}

// WithTenant runs fn in a transaction restricted to one tenant. It commits when
// fn returns nil and rolls back on an error or a panic.
//
// A nested call for the same tenant joins the active transaction. If it fails,
// only its own work is undone, and the caller decides whether to continue.
func WithTenant(ctx context.Context, db *gorm.DB, id uuid.UUID, fn func(ctx context.Context) error) error {
	if id == uuid.Nil {
		return ErrMissingTenant
	}
	if active, err := txctx.FromContext(ctx); err == nil {
		if ctx.Value(contextKey{}) != id {
			return ErrTenantMismatch
		}
		return active.Transaction(func(tx *gorm.DB) error {
			return fn(txctx.With(ctx, tx))
		})
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The third argument limits the setting to this transaction.
		if err := tx.Exec("SELECT set_config('app.current_tenant', ?, true)", id.String()).Error; err != nil {
			return fmt.Errorf("tenant: set current tenant: %w", err)
		}
		return fn(txctx.With(context.WithValue(ctx, contextKey{}, id), tx))
	})
}

// Detached returns a context without the transaction and the tenant of ctx,
// for work that opens transactions of other tenants. Its cancellation and
// values otherwise stay.
func Detached(ctx context.Context) context.Context {
	return txctx.With(context.WithValue(ctx, contextKey{}, nil), nil)
}
