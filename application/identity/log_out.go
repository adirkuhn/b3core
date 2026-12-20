package identity

import (
	"context"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

// LogOutInput identifies the session to end.
type LogOutInput struct {
	Token         string
	Identity      identity.Identity
	CorrelationID uuid.UUID
}

// LogOut ends a session.
type LogOut struct {
	transactor application.Transactor
	sessions   identity.Sessions
	recorder   events.Recorder
	clock      application.Clock
}

// NewLogOut wires the use case.
func NewLogOut(transactor application.Transactor, sessions identity.Sessions, recorder events.Recorder, clock application.Clock) *LogOut {
	return &LogOut{transactor, sessions, recorder, clock}
}

// Execute succeeds without an event when the session has already ended.
func (uc *LogOut) Execute(ctx context.Context, input LogOutInput) error {
	user := input.Identity
	origin := events.Origin{ActorURI: identity.URI(user.UserID), CorrelationID: input.CorrelationID}
	event, err := events.NewSessionEnded(user.TenantID, user.UserID, origin, uc.clock.Now())
	if err != nil {
		return err
	}
	return uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		existed, err := uc.sessions.Delete(ctx, identity.HashSessionToken(input.Token))
		if err != nil || !existed {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
}
