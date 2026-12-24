package identity

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
)

// SettingValues reads the stored settings in a transaction of the system tenant.
type SettingValues interface {
	All(ctx context.Context) (map[string]string, error)
}

// Grant says who sends a request with an API key and what it may do.
type Grant struct {
	Identity identity.Identity
	KeyID    uuid.UUID
	MayWrite bool
	// Realtime is a key that may only send the bars of a MetaTrader 5.
	Realtime          bool
	MarketData        bool
	RequestsPerMinute int
}

// AuthenticateKey finds the user of an API key.
type AuthenticateKey struct {
	directory  identity.KeyDirectory
	transactor application.Transactor
	keys       identity.APIKeys
	values     SettingValues
	clock      application.Clock
}

// NewAuthenticateKey wires the use case.
func NewAuthenticateKey(directory identity.KeyDirectory, transactor application.Transactor, keys identity.APIKeys, values SettingValues,
	clock application.Clock) *AuthenticateKey {
	return &AuthenticateKey{directory, transactor, keys, values, clock}
}

// Execute returns ErrNotAuthenticated for an unknown, expired or revoked key.
func (uc *AuthenticateKey) Execute(ctx context.Context, token string) (Grant, error) {
	if !identity.IsAPIKeyToken(token) {
		return Grant{}, identity.ErrNotAuthenticated
	}
	use, found, err := uc.directory.IdentityByAPIKey(ctx, identity.HashToken(token))
	if err != nil {
		return Grant{}, fmt.Errorf("find API key: %w", err)
	}
	if !found {
		return Grant{}, identity.ErrNotAuthenticated
	}
	if now := uc.clock.Now(); use.LastUsedAt == nil || now.Sub(*use.LastUsedAt) >= touchInterval {
		err = uc.transactor.WithTenant(ctx, use.Identity.TenantID, func(ctx context.Context) error {
			return uc.keys.Touch(ctx, use.KeyID, now)
		})
		if err != nil {
			return Grant{}, fmt.Errorf("note use of API key: %w", err)
		}
	}
	grant := Grant{Identity: use.Identity, KeyID: use.KeyID, MayWrite: use.Access == identity.WriteAccess,
		Realtime: use.Access == identity.RealtimeAccess}
	err = uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.values.All(ctx)
		grant.MarketData, grant.RequestsPerMinute = settings.Values(values).APIPolicy()
		return err
	})
	if err != nil {
		return Grant{}, fmt.Errorf("read API settings: %w", err)
	}
	return grant, nil
}
