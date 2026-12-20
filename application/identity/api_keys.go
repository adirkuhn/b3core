package identity

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

// APIKeys manages the keys of a user. An owner reaches all keys of the tenant.
type APIKeys struct {
	transactor application.Transactor
	keys       identity.APIKeys
	recorder   events.Recorder
	clock      application.Clock
}

// NewAPIKeys wires the use cases.
func NewAPIKeys(transactor application.Transactor, keys identity.APIKeys, recorder events.Recorder, clock application.Clock) *APIKeys {
	return &APIKeys{transactor, keys, recorder, clock}
}

// CreateAPIKeyInput describes a key for the logged in user.
type CreateAPIKeyInput struct {
	User   identity.Identity
	Name   string
	Access identity.Access
	Days   int
	Origin events.Origin
}

// Create returns the key and its token. The token cannot be shown again.
func (uc *APIKeys) Create(ctx context.Context, input CreateAPIKeyInput) (identity.APIKey, string, error) {
	now := uc.clock.Now()
	key, token, err := identity.NewAPIKey(input.User, input.Name, input.Access, input.Days, now)
	if err != nil {
		return identity.APIKey{}, "", err
	}
	event, err := events.NewAPIKeyCreated(key.TenantID, key.ID, input.Origin, now)
	if err != nil {
		return identity.APIKey{}, "", err
	}
	err = uc.transactor.WithTenant(ctx, key.TenantID, func(ctx context.Context) error {
		count, err := uc.keys.CountValid(ctx, key.UserID, now)
		if err != nil {
			return err
		}
		if count >= identity.MaxAPIKeys {
			return identity.ErrTooManyAPIKeys
		}
		if err := uc.keys.Create(ctx, key); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
	if err != nil {
		return identity.APIKey{}, "", fmt.Errorf("create API key: %w", err)
	}
	return key, token, nil
}

// List returns a page of keys.
func (uc *APIKeys) List(ctx context.Context, user identity.Identity, page identity.Page) (found []identity.APIKey, err error) {
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		found, err = uc.keys.List(ctx, reachOf(user), page)
		return err
	})
	return found, err
}

// Revoke ends a key at once.
func (uc *APIKeys) Revoke(ctx context.Context, user identity.Identity, id uuid.UUID, origin events.Origin) error {
	event, err := events.NewAPIKeyRevoked(user.TenantID, id, origin, uc.clock.Now())
	if err != nil {
		return err
	}
	return uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		existed, err := uc.keys.Delete(ctx, id, reachOf(user))
		if err != nil {
			return err
		}
		if !existed {
			return identity.ErrAPIKeyNotFound
		}
		return uc.recorder.Record(ctx, event)
	})
}

// reachOf returns whose keys the user may see. No user means the whole tenant.
func reachOf(user identity.Identity) uuid.NullUUID {
	if user.Role == identity.RoleOwner {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: user.UserID, Valid: true}
}
