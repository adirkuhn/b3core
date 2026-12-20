package identity

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

// GoogleInput contains the verified ID of a Google account.
type GoogleInput struct {
	Subject       string
	CorrelationID uuid.UUID
}

// LogInWithGoogle starts a session for the user linked to a Google account.
type LogInWithGoogle struct {
	directory identity.Directory
	sessions  sessionStarter
}

// NewLogInWithGoogle wires the use case.
func NewLogInWithGoogle(directory identity.Directory, transactor application.Transactor, sessions identity.Sessions,
	recorder events.Recorder, clock application.Clock) *LogInWithGoogle {
	return &LogInWithGoogle{directory, sessionStarter{transactor, sessions, recorder, clock}}
}

// Execute returns ErrGoogleNotLinked when no user is linked. It never matches
// by email address, because that would let its owner take over the account.
func (uc *LogInWithGoogle) Execute(ctx context.Context, input GoogleInput) (LogInOutput, error) {
	login, found, err := uc.directory.LoginByGoogle(ctx, input.Subject)
	if err != nil {
		return LogInOutput{}, fmt.Errorf("find login: %w", err)
	}
	if !found {
		return LogInOutput{}, identity.ErrGoogleNotLinked
	}
	return uc.sessions.start(ctx, login, input.CorrelationID)
}
