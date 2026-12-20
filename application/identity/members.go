package identity

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

// Members lets an owner manage the users of the tenant.
type Members struct {
	transactor application.Transactor
	members    identity.Members
	hasher     PasswordHasher
	recorder   events.Recorder
	clock      application.Clock
}

// NewMembers wires the use cases.
func NewMembers(transactor application.Transactor, members identity.Members, hasher PasswordHasher, recorder events.Recorder,
	clock application.Clock) *Members {
	return &Members{transactor, members, hasher, recorder, clock}
}

// CreateMemberInput contains the credentials that the owner hands over.
type CreateMemberInput struct {
	User     identity.Identity
	Email    string
	Password string
	Origin   events.Origin
}

// List returns a page of users.
func (uc *Members) List(ctx context.Context, user identity.Identity, page identity.Page) (found []identity.User, err error) {
	if user.Role != identity.RoleOwner {
		return nil, identity.ErrNotOwner
	}
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		found, err = uc.members.List(ctx, page)
		return err
	})
	return found, err
}

// Create adds a member to the tenant of the owner.
func (uc *Members) Create(ctx context.Context, input CreateMemberInput) (identity.User, error) {
	if input.User.Role != identity.RoleOwner {
		return identity.User{}, identity.ErrNotOwner
	}
	member, err := newUser(ctx, uc.hasher, input.Email, input.Password)
	if err != nil {
		return identity.User{}, err
	}
	member.TenantID, member.Role, member.CreatedAt = input.User.TenantID, identity.RoleMember, uc.clock.Now()
	event, err := events.NewUserCreated(member.TenantID, member.ID, input.Origin, member.CreatedAt)
	if err != nil {
		return identity.User{}, err
	}
	err = uc.transactor.WithTenant(ctx, member.TenantID, func(ctx context.Context) error {
		if err := uc.members.Create(ctx, member); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
	if err != nil {
		return identity.User{}, fmt.Errorf("create member: %w", err)
	}
	return member, nil
}

// Remove deletes a member with their data.
func (uc *Members) Remove(ctx context.Context, user identity.Identity, id uuid.UUID, origin events.Origin) error {
	if user.Role != identity.RoleOwner {
		return identity.ErrNotOwner
	}
	event, err := events.NewUserRemoved(user.TenantID, id, origin, uc.clock.Now())
	if err != nil {
		return err
	}
	return uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		existed, err := uc.members.RemoveMember(ctx, id)
		if err != nil {
			return err
		}
		if !existed {
			return identity.ErrUserNotFound
		}
		return uc.recorder.Record(ctx, event)
	})
}
