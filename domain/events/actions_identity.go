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

// APIKeyPayload is the payload of events about an API key.
type APIKeyPayload struct {
	APIKeyID uuid.UUID `json:"api_key_id" doc:"The API key"`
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
	userRemoved = define(Definition{
		Type: "identity.user.removed", SchemaVersion: 1,
		Description: "An owner removed a member with all their data.", Payload: UserPayload{},
	})
	passwordChanged = define(Definition{
		Type: "identity.user.password_changed", SchemaVersion: 1,
		Description: "A user changed their password.", Payload: UserPayload{},
	})
	apiKeyCreated = define(Definition{
		Type: "identity.api_key.created", SchemaVersion: 1,
		Description: "A user created an API key.", Payload: APIKeyPayload{},
	})
	apiKeyRevoked = define(Definition{
		Type: "identity.api_key.revoked", SchemaVersion: 1,
		Description: "An API key was revoked.", Payload: APIKeyPayload{},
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

// NewUserRemoved reports that a member is gone.
func NewUserRemoved(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(userRemoved, tenantID, userID, origin, at)
}

// NewPasswordChanged reports that a user has a new password.
func NewPasswordChanged(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(passwordChanged, tenantID, userID, origin, at)
}

// NewAPIKeyCreated reports that a program can act as a user.
func NewAPIKeyCreated(tenantID, keyID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newEvent(apiKeyCreated, tenantID, urn.New("api-key", keyID), origin, at, APIKeyPayload{APIKeyID: keyID})
}

// NewAPIKeyRevoked reports that a key no longer works.
func NewAPIKeyRevoked(tenantID, keyID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newEvent(apiKeyRevoked, tenantID, urn.New("api-key", keyID), origin, at, APIKeyPayload{APIKeyID: keyID})
}
