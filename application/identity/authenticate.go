package identity

import (
	"context"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/identity"
)

// touchInterval limits how often a request writes to the database.
const touchInterval = 5 * time.Minute

// Authenticate finds the user of a session token.
type Authenticate struct {
	directory  identity.Directory
	transactor application.Transactor
	sessions   identity.Sessions
	clock      application.Clock
}

// NewAuthenticate wires the use case.
func NewAuthenticate(directory identity.Directory, transactor application.Transactor, sessions identity.Sessions, clock application.Clock) *Authenticate {
	return &Authenticate{directory, transactor, sessions, clock}
}

// Execute returns ErrNotAuthenticated when there is no valid session.
func (uc *Authenticate) Execute(ctx context.Context, token string) (identity.Identity, error) {
	hash := identity.HashSessionToken(token)
	user, found, err := uc.directory.IdentityBySession(ctx, hash)
	if err != nil {
		return identity.Identity{}, fmt.Errorf("find session: %w", err)
	}
	if !found {
		return identity.Identity{}, identity.ErrNotAuthenticated
	}
	now := uc.clock.Now()
	if now.Sub(user.LastSeenAt) < touchInterval {
		return user, nil
	}
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		return uc.sessions.Touch(ctx, hash, now)
	})
	if err != nil {
		return identity.Identity{}, fmt.Errorf("extend session: %w", err)
	}
	return user, nil
}
