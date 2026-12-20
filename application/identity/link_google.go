package identity

import (
	"context"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

// LinkGoogleInput contains the logged in user and a verified Google account.
type LinkGoogleInput struct {
	Identity      identity.Identity
	Subject       string
	CorrelationID uuid.UUID
}

// LinkGoogle lets a user log in with Google from now on.
type LinkGoogle struct {
	transactor application.Transactor
	users      identity.Users
	recorder   events.Recorder
	clock      application.Clock
}

// NewLinkGoogle wires the use case.
func NewLinkGoogle(transactor application.Transactor, users identity.Users, recorder events.Recorder, clock application.Clock) *LinkGoogle {
	return &LinkGoogle{transactor, users, recorder, clock}
}

// Execute returns ErrGoogleTaken when another user has the account.
func (uc *LinkGoogle) Execute(ctx context.Context, input LinkGoogleInput) error {
	user := input.Identity
	origin := events.Origin{ActorURI: identity.URI(user.UserID), CorrelationID: input.CorrelationID}
	event, err := events.NewGoogleLinked(user.TenantID, user.UserID, origin, uc.clock.Now())
	if err != nil {
		return err
	}
	return uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		if err := uc.users.LinkGoogle(ctx, user.UserID, input.Subject); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
}
