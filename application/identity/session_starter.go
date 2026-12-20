package identity

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

// sessionStarter is the last step of every way to log in.
type sessionStarter struct {
	transactor application.Transactor
	sessions   identity.Sessions
	recorder   events.Recorder
	clock      application.Clock
}

func (uc sessionStarter) start(ctx context.Context, login identity.Login, correlationID uuid.UUID) (LogInOutput, error) {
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
