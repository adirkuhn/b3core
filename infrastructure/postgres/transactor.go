package postgres

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/internal/tenant"
)

// Transactor implements application.Transactor.
type Transactor struct {
	db *gorm.DB
}

var _ application.Transactor = (*Transactor)(nil)

// NewTransactor returns a transactor that uses the given connection pool.
func NewTransactor(db *gorm.DB) *Transactor {
	return &Transactor{db: db}
}

// WithTenant runs fn in a transaction restricted to one tenant.
func (t *Transactor) WithTenant(ctx context.Context, id uuid.UUID, fn func(ctx context.Context) error) error {
	return tenant.WithTenant(ctx, t.db, id, fn)
}
