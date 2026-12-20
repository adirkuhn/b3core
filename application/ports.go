package application

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Transactor runs work in a transaction restricted to one tenant. It commits
// when fn returns nil and rolls back otherwise.
type Transactor interface {
	WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(ctx context.Context) error) error
}

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}
