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

// SetUpInput describes the first tenant and its owner.
type SetUpInput struct {
	Token         string
	TenantName    string
	Email         string
	Password      string
	CorrelationID uuid.UUID
}

// SetUpOutput identifies what was created.
type SetUpOutput struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
}

// TenantCreator is the use case that creates tenants.
type TenantCreator interface {
	Execute(ctx context.Context, input tenancy.CreateTenantInput) (tenancy.CreateTenantOutput, error)
}

// SetUp creates the first tenant and the first platform admin.
type SetUp struct {
	token      SetupToken
	hasher     PasswordHasher
	transactor application.Transactor
	tenants    TenantCreator
	users      identity.Users
	recorder   events.Recorder
	clock      application.Clock
}

// NewSetUp wires the use case.
func NewSetUp(token SetupToken, hasher PasswordHasher, transactor application.Transactor, tenants TenantCreator,
	users identity.Users, recorder events.Recorder, clock application.Clock) *SetUp {
	return &SetUp{token, hasher, transactor, tenants, users, recorder, clock}
}

// Execute returns ErrSetupRefused for a wrong token and once an admin exists.
func (uc *SetUp) Execute(ctx context.Context, input SetUpInput) (SetUpOutput, error) {
	// Checked first, so that nobody without the token causes expensive work.
	if !uc.token.Matches(input.Token) {
		return SetUpOutput{}, identity.ErrSetupRefused
	}
	email, err := identity.NormalizeEmail(input.Email)
	if err != nil {
		return SetUpOutput{}, err
	}
	if err := identity.ValidatePassword(input.Password); err != nil {
		return SetUpOutput{}, err
	}
	hash, err := uc.hasher.Hash(ctx, input.Password)
	if err != nil {
		return SetUpOutput{}, fmt.Errorf("hash password: %w", err)
	}
	user := identity.User{
		ID:            uuid.Must(uuid.NewV7()),
		TenantID:      uuid.Must(uuid.NewV7()),
		Email:         email,
		PasswordHash:  hash,
		Role:          identity.RoleOwner,
		PlatformAdmin: true,
		CreatedAt:     uc.clock.Now(),
	}
	origin := events.Origin{ActorURI: user.URI(), CorrelationID: input.CorrelationID}
	event, err := events.NewUserCreated(user.TenantID, user.ID, origin, user.CreatedAt)
	if err != nil {
		return SetUpOutput{}, err
	}
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		done, err := uc.users.LockPlatformAdmins(ctx)
		if err != nil {
			return err
		}
		if done {
			return identity.ErrSetupRefused
		}
		tenant := tenancy.CreateTenantInput{ID: user.TenantID, Name: input.TenantName, Origin: origin}
		if _, err := uc.tenants.Execute(ctx, tenant); err != nil {
			return err
		}
		if err := uc.users.Create(ctx, user); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
	if err != nil {
		return SetUpOutput{}, fmt.Errorf("set up: %w", err)
	}
	return SetUpOutput{TenantID: user.TenantID, UserID: user.ID}, nil
}
