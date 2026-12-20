package identity

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/application/tenancy"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

// OpenTenantInput describes a tenant and its owner.
type OpenTenantInput struct {
	TenantName string
	Email      string
	Password   string
	Origin     events.Origin
}

// OpenTenant creates a tenant with its owner, for a platform admin.
type OpenTenant struct{ opener tenantOpener }

// NewOpenTenant wires the use case.
func NewOpenTenant(hasher PasswordHasher, transactor application.Transactor, tenants TenantCreator,
	users identity.Users, recorder events.Recorder, clock application.Clock) *OpenTenant {
	return &OpenTenant{tenantOpener{hasher, transactor, tenants, users, recorder, clock}}
}

// Execute creates both or nothing.
func (uc *OpenTenant) Execute(ctx context.Context, input OpenTenantInput) (SetUpOutput, error) {
	owner := ownerInput{TenantName: input.TenantName, Email: input.Email, Password: input.Password}
	out, err := uc.opener.open(ctx, owner, func(uuid.UUID) events.Origin { return input.Origin },
		func(context.Context) error { return nil })
	if err != nil {
		return SetUpOutput{}, fmt.Errorf("open tenant: %w", err)
	}
	return out, nil
}

type ownerInput struct {
	TenantName, Email, Password string
	PlatformAdmin               bool
}

// tenantOpener creates a tenant together with its owner.
type tenantOpener struct {
	hasher     PasswordHasher
	transactor application.Transactor
	tenants    TenantCreator
	users      identity.Users
	recorder   events.Recorder
	clock      application.Clock
}

// open runs check first in the transaction that creates the tenant.
func (o tenantOpener) open(ctx context.Context, input ownerInput, originOf func(userID uuid.UUID) events.Origin,
	check func(context.Context) error) (SetUpOutput, error) {
	user, err := newUser(ctx, o.hasher, input.Email, input.Password)
	if err != nil {
		return SetUpOutput{}, err
	}
	user.TenantID, user.Role = uuid.Must(uuid.NewV7()), identity.RoleOwner
	user.PlatformAdmin, user.CreatedAt = input.PlatformAdmin, o.clock.Now()
	origin := originOf(user.ID)
	event, err := events.NewUserCreated(user.TenantID, user.ID, origin, user.CreatedAt)
	if err != nil {
		return SetUpOutput{}, err
	}
	err = o.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		if err := check(ctx); err != nil {
			return err
		}
		tenant := tenancy.CreateTenantInput{ID: user.TenantID, Name: input.TenantName, Origin: origin}
		if _, err := o.tenants.Execute(ctx, tenant); err != nil {
			return err
		}
		if err := o.users.Create(ctx, user); err != nil {
			return err
		}
		return o.recorder.Record(ctx, event)
	})
	if err != nil {
		return SetUpOutput{}, err
	}
	return SetUpOutput{TenantID: user.TenantID, UserID: user.ID}, nil
}

// newUser checks the credentials of a new user and hashes the password.
func newUser(ctx context.Context, hasher PasswordHasher, address, password string) (identity.User, error) {
	email, err := identity.NormalizeEmail(address)
	if err != nil {
		return identity.User{}, err
	}
	if err := identity.ValidatePassword(password); err != nil {
		return identity.User{}, err
	}
	hash, err := hasher.Hash(ctx, password)
	if err != nil {
		return identity.User{}, fmt.Errorf("hash password: %w", err)
	}
	return identity.User{ID: uuid.Must(uuid.NewV7()), Email: email, PasswordHash: hash}, nil
}
