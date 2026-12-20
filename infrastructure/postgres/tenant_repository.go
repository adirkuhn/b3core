// Package postgres contains the PostgreSQL adapters.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/tenancy"
	"github.com/adirkuhn/b3core/internal/txctx"
)

type tenantModel struct {
	ID        uuid.UUID `gorm:"primaryKey"`
	Name      string
	CreatedAt time.Time
}

func (tenantModel) TableName() string { return "tenants" }

// TenantRepository implements tenancy.Repository.
type TenantRepository struct{}

var _ tenancy.Repository = TenantRepository{}

// Create inserts a tenant.
func (TenantRepository) Create(ctx context.Context, t tenancy.Tenant) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	if err := tx.Create(&tenantModel{ID: t.ID, Name: t.Name, CreatedAt: t.CreatedAt}).Error; err != nil {
		return fmt.Errorf("insert tenant: %w", err)
	}
	return nil
}
