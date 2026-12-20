// Package txctx carries the active database transaction in a context.
package txctx

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// ErrNoTransaction means that code touched the database outside a transaction.
var ErrNoTransaction = errors.New("txctx: no transaction in context")

type contextKey struct{}

// With returns a context that carries the transaction.
func With(ctx context.Context, tx *gorm.DB) context.Context {
	return context.WithValue(ctx, contextKey{}, tx)
}

// FromContext returns the active transaction, bound to ctx.
func FromContext(ctx context.Context) (*gorm.DB, error) {
	tx, _ := ctx.Value(contextKey{}).(*gorm.DB)
	if tx == nil {
		return nil, ErrNoTransaction
	}
	return tx.WithContext(ctx), nil
}
