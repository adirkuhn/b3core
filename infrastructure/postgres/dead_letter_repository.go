package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/adirkuhn/b3core/domain/observability"
	"github.com/adirkuhn/b3core/internal/txctx"
)

type deadLetterModel struct {
	ID         uuid.UUID `gorm:"primaryKey"`
	TenantID   uuid.UUID
	EventID    uuid.UUID
	Status     string
	ResolvedAt sql.NullTime
}

func (deadLetterModel) TableName() string { return "dead_letters" }

// DeadLetterRepository implements observability.Repository.
type DeadLetterRepository struct{}

var _ observability.Repository = DeadLetterRepository{}

// FindForUpdate locks and returns a dead letter of the current tenant.
func (DeadLetterRepository) FindForUpdate(ctx context.Context, id uuid.UUID) (observability.DeadLetter, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return observability.DeadLetter{}, err
	}
	var model deadLetterModel
	err = tx.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Take(&model, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return observability.DeadLetter{}, observability.ErrDeadLetterNotFound
	}
	if err != nil {
		return observability.DeadLetter{}, fmt.Errorf("find dead letter: %w", err)
	}
	return observability.DeadLetter{
		ID:         model.ID,
		TenantID:   model.TenantID,
		EventID:    model.EventID,
		Status:     observability.Status(model.Status),
		ResolvedAt: model.ResolvedAt.Time,
	}, nil
}

// SaveResolution stores the status and the resolution time.
func (DeadLetterRepository) SaveResolution(ctx context.Context, d observability.DeadLetter) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	err = tx.Model(&deadLetterModel{ID: d.ID}).Select("status", "resolved_at").
		Updates(deadLetterModel{Status: string(d.Status), ResolvedAt: sql.NullTime{Time: d.ResolvedAt, Valid: true}}).Error
	if err != nil {
		return fmt.Errorf("save dead letter resolution: %w", err)
	}
	return nil
}
