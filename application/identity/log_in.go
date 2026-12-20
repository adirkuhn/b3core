package identity

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

// LogInInput contains the credentials and where they come from.
type LogInInput struct {
	Email         string
	Password      string
	Address       string
	CorrelationID uuid.UUID
}

// LogInOutput contains the session token. Only the client may keep it.
type LogInOutput struct {
	Token     string
	ExpiresAt time.Time
}

// LogIn checks credentials and starts a session.
type LogIn struct {
	directory  identity.Directory
	hasher     PasswordHasher
	limiter    AttemptLimiter
	transactor application.Transactor
	sessions   identity.Sessions
	recorder   events.Recorder
	clock      application.Clock
}

// NewLogIn wires the use case.
func NewLogIn(directory identity.Directory, hasher PasswordHasher, limiter AttemptLimiter, transactor application.Transactor,
	sessions identity.Sessions, recorder events.Recorder, clock application.Clock) *LogIn {
	return &LogIn{directory, hasher, limiter, transactor, sessions, recorder, clock}
}

// Execute returns ErrInvalidCredentials without telling which part is wrong.
func (uc *LogIn) Execute(ctx context.Context, input LogInInput) (LogInOutput, error) {
	email, emailErr := identity.NormalizeEmail(input.Email)
	if !uc.limiter.Take(email, input.Address) {
		return LogInOutput{}, identity.ErrTooManyAttempts
	}
	var login identity.Login
	if emailErr == nil {
		var err error
		if login, _, err = uc.directory.LoginByEmail(ctx, email); err != nil {
			return LogInOutput{}, fmt.Errorf("find login: %w", err)
		}
	}
	// An unknown user has an empty hash, which takes as long to refuse.
	matches, err := uc.hasher.Verify(ctx, input.Password, login.PasswordHash)
	if err != nil {
		return LogInOutput{}, fmt.Errorf("verify password: %w", err)
	}
	if !matches {
		return LogInOutput{}, identity.ErrInvalidCredentials
	}
	uc.limiter.Reset(email, input.Address)
	return uc.start(ctx, login, input.CorrelationID)
}

func (uc *LogIn) start(ctx context.Context, login identity.Login, correlationID uuid.UUID) (LogInOutput, error) {
	now := uc.clock.Now()
	token := identity.NewSessionToken()
	session := identity.Session{
		TokenHash: identity.HashSessionToken(token),
		TenantID:  login.TenantID,
		UserID:    login.UserID,
		CreatedAt: now,
		ExpiresAt: now.Add(identity.SessionLifetime),
	}
	origin := events.Origin{ActorURI: identity.URI(login.UserID), CorrelationID: correlationID}
	event, err := events.NewSessionStarted(login.TenantID, login.UserID, origin, now)
	if err != nil {
		return LogInOutput{}, err
	}
	err = uc.transactor.WithTenant(ctx, login.TenantID, func(ctx context.Context) error {
		if err := uc.sessions.Create(ctx, session); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
	if err != nil {
		return LogInOutput{}, fmt.Errorf("start session: %w", err)
	}
	return LogInOutput{Token: token, ExpiresAt: session.ExpiresAt}, nil
}
