// Package observability models how the platform reports and repairs its own
// failures.
package observability

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrDeadLetterNotFound means that the tenant has no such dead letter.
	ErrDeadLetterNotFound = errors.New("observability: dead letter not found")
	// ErrAlreadyResolved means that the dead letter was retried or archived.
	ErrAlreadyResolved = errors.New("observability: dead letter already resolved")
)

// Status is the state of a dead letter.
type Status string

// The states of a dead letter. Only an open one can change.
const (
	StatusOpen     Status = "open"
	StatusRetried  Status = "retried"
	StatusArchived Status = "archived"
)

// DeadLetter is an event that could not be delivered.
type DeadLetter struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	EventID    uuid.UUID
	Status     Status
	ResolvedAt time.Time
}

// Retry marks the dead letter for another delivery.
func (d DeadLetter) Retry(at time.Time) (DeadLetter, error) {
	return d.resolve(StatusRetried, at)
}

// Archive closes the dead letter without another delivery.
func (d DeadLetter) Archive(at time.Time) (DeadLetter, error) {
	return d.resolve(StatusArchived, at)
}

func (d DeadLetter) resolve(status Status, at time.Time) (DeadLetter, error) {
	if d.Status != StatusOpen {
		return DeadLetter{}, ErrAlreadyResolved
	}
	d.Status, d.ResolvedAt = status, at
	return d, nil
}

// Repository stores dead letters in the active transaction.
type Repository interface {
	// FindForUpdate locks and returns a dead letter of the current tenant, or
	// ErrDeadLetterNotFound.
	FindForUpdate(ctx context.Context, id uuid.UUID) (DeadLetter, error)
	// SaveResolution stores the status and the resolution time.
	SaveResolution(ctx context.Context, deadLetter DeadLetter) error
}
