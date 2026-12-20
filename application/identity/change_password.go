package identity

import (
	"context"
	"fmt"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

// ChangePasswordInput contains both passwords and the session that stays.
type ChangePasswordInput struct {
	User         identity.Identity
	Current      string
	New          string
	SessionToken string
	Address      string
	Origin       events.Origin
}

// ChangePassword replaces the password of the logged in user.
type ChangePassword struct {
	directory  identity.Directory
	hasher     PasswordHasher
	limiter    AttemptLimiter
	transactor application.Transactor
	members    identity.Members
	recorder   events.Recorder
	clock      application.Clock
}

// NewChangePassword wires the use case.
func NewChangePassword(directory identity.Directory, hasher PasswordHasher, limiter AttemptLimiter, transactor application.Transactor,
	members identity.Members, recorder events.Recorder, clock application.Clock) *ChangePassword {
	return &ChangePassword{directory, hasher, limiter, transactor, members, recorder, clock}
}

// Execute asks for the current password, so that an open browser is not enough
// to take over an account. It ends all other sessions.
func (uc *ChangePassword) Execute(ctx context.Context, input ChangePasswordInput) error {
	if err := identity.ValidatePassword(input.New); err != nil {
		return err
	}
	if !uc.limiter.Take(input.User.Email, input.Address) {
		return identity.ErrTooManyAttempts
	}
	login, _, err := uc.directory.LoginByEmail(ctx, input.User.Email)
	if err != nil {
		return fmt.Errorf("find login: %w", err)
	}
	matches, err := uc.hasher.Verify(ctx, input.Current, login.PasswordHash)
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	if !matches {
		return identity.ErrWrongPassword
	}
	uc.limiter.Reset(input.User.Email, input.Address)
	hash, err := uc.hasher.Hash(ctx, input.New)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	user := input.User
	event, err := events.NewPasswordChanged(user.TenantID, user.UserID, input.Origin, uc.clock.Now())
	if err != nil {
		return err
	}
	return uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		if err := uc.members.SetPassword(ctx, user.UserID, hash); err != nil {
			return err
		}
		if err := uc.members.EndOtherSessions(ctx, user.UserID, identity.HashToken(input.SessionToken)); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
}
