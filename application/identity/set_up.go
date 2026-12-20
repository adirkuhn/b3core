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
	token  SetupToken
	admins identity.Users
	opener tenantOpener
}

// NewSetUp wires the use case.
func NewSetUp(token SetupToken, hasher PasswordHasher, transactor application.Transactor, tenants TenantCreator,
	users identity.Users, recorder events.Recorder, clock application.Clock) *SetUp {
	return &SetUp{token, users, tenantOpener{hasher, transactor, tenants, users, recorder, clock}}
}

// Execute returns ErrSetupRefused for a wrong token and once an admin exists.
func (uc *SetUp) Execute(ctx context.Context, input SetUpInput) (SetUpOutput, error) {
	// Checked first, so that nobody without the token causes expensive work.
	if !uc.token.Matches(input.Token) {
		return SetUpOutput{}, identity.ErrSetupRefused
	}
	owner := ownerInput{TenantName: input.TenantName, Email: input.Email, Password: input.Password, PlatformAdmin: true}
	out, err := uc.opener.open(ctx, owner, func(userID uuid.UUID) events.Origin {
		return events.Origin{ActorURI: identity.URI(userID), CorrelationID: input.CorrelationID}
	}, func(ctx context.Context) error {
		done, err := uc.admins.LockPlatformAdmins(ctx)
		if err == nil && done {
			err = identity.ErrSetupRefused
		}
		return err
	})
	if err != nil {
		return SetUpOutput{}, fmt.Errorf("set up: %w", err)
	}
	return out, nil
}
