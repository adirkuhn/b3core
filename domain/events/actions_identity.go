package events

import (
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// UserPayload is the payload of events about a user.
type UserPayload struct {
	UserID uuid.UUID `json:"user_id" doc:"The user"`
}

var (
	userCreated = define(Definition{
		Type: "identity.user.created", SchemaVersion: 1,
		Description: "A user was created.", Payload: UserPayload{},
	})
	sessionStarted = define(Definition{
		Type: "identity.session.started", SchemaVersion: 1,
		Description: "A user logged in.", Payload: UserPayload{},
	})
	googleLinked = define(Definition{
		Type: "identity.user.google_linked", SchemaVersion: 1,
		Description: "A user linked a Google account.", Payload: UserPayload{},
	})
	sessionEnded = define(Definition{
		Type: "identity.session.ended", SchemaVersion: 1,
		Description: "A user logged out.", Payload: UserPayload{},
	})
)

// NewUserCreated reports that a user was created.
func NewUserCreated(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(userCreated, tenantID, userID, origin, at)
}

// NewSessionStarted reports that a user logged in.
func NewSessionStarted(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(sessionStarted, tenantID, userID, origin, at)
}

// NewSessionEnded reports that a user logged out.
func NewSessionEnded(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(sessionEnded, tenantID, userID, origin, at)
}

// NewGoogleLinked reports that a user can log in with Google.
func NewGoogleLinked(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(googleLinked, tenantID, userID, origin, at)
}

func newUserEvent(def Definition, tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newEvent(def, tenantID, urn.New("user", userID), origin, at, UserPayload{UserID: userID})
}
