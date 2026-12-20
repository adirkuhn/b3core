// Package identity models the people who use the platform and their sessions.
package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// Errors that callers can act on.
var (
	ErrInvalidEmail        = errors.New("identity: invalid email address")
	ErrInvalidPassword     = errors.New("identity: the password must have 12 to 128 characters")
	ErrInvalidCredentials  = errors.New("identity: wrong email or password")
	ErrTooManyAttempts     = errors.New("identity: too many attempts")
	ErrNotAuthenticated    = errors.New("identity: not authenticated")
	ErrEmailTaken          = errors.New("identity: email address is already in use")
	ErrGoogleNotConfigured = errors.New("identity: Google login is not configured")
	ErrGoogleRefused       = errors.New("identity: Google login was refused")
	ErrGoogleNotLinked     = errors.New("identity: no user is linked to this Google account")
	ErrGoogleTaken         = errors.New("identity: the Google account is linked to another user")
	ErrSetupRefused        = errors.New("identity: wrong setup token or setup already done")
	ErrNotOwner            = errors.New("identity: only an owner can do this")
	ErrUserNotFound        = errors.New("identity: user not found")
	ErrWrongPassword       = errors.New("identity: the current password is wrong")
)

// SessionLifetime is how long a session lasts at most.
const SessionLifetime = 30 * 24 * time.Hour

// Role is what a user may do inside the tenant.
type Role string

// The roles in a tenant.
const (
	RoleOwner  Role = "owner"
	RoleMember Role = "member"
)

// User is a person with access to one tenant.
type User struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	Email         string
	PasswordHash  string
	Role          Role
	PlatformAdmin bool
	CreatedAt     time.Time
}

// URI returns the canonical URI of the user.
func (u User) URI() string { return URI(u.ID) }

// URI returns the canonical URI of a user.
func URI(userID uuid.UUID) string { return urn.New("user", userID) }

// Identity is the authenticated user of a request.
type Identity struct {
	UserID        uuid.UUID
	TenantID      uuid.UUID
	Email         string
	Role          Role
	PlatformAdmin bool
	LastSeenAt    time.Time
}

// Login is what is needed to check a password.
type Login struct {
	UserID       uuid.UUID
	TenantID     uuid.UUID
	PasswordHash string
}

// Session is a login that stays valid until it expires or ends.
type Session struct {
	TokenHash [32]byte
	TenantID  uuid.UUID
	UserID    uuid.UUID
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Users stores users in the active transaction.
type Users interface {
	// Create returns ErrEmailTaken when another user has the address.
	Create(ctx context.Context, user User) error
	// LockPlatformAdmins blocks other setups until the transaction ends and
	// reports whether a platform admin exists.
	LockPlatformAdmins(ctx context.Context) (exists bool, err error)
	// LinkGoogle returns ErrGoogleTaken when another user has the account.
	LinkGoogle(ctx context.Context, userID uuid.UUID, subject string) error
}

// Sessions stores sessions in the active transaction.
type Sessions interface {
	Create(ctx context.Context, session Session) error
	Touch(ctx context.Context, tokenHash [32]byte, at time.Time) error
	// Delete reports whether the session existed.
	Delete(ctx context.Context, tokenHash [32]byte) (bool, error)
}

// Directory finds users before their tenant is known.
type Directory interface {
	// LoginByEmail returns false when there is no such user.
	LoginByEmail(ctx context.Context, email string) (Login, bool, error)
	// LoginByGoogle returns false when no user is linked to the account.
	LoginByGoogle(ctx context.Context, subject string) (Login, bool, error)
	// IdentityBySession returns false when there is no valid session.
	IdentityBySession(ctx context.Context, tokenHash [32]byte) (Identity, bool, error)
}

// NormalizeEmail returns the form in which an address is stored and compared.
func NormalizeEmail(address string) (string, error) {
	address = strings.TrimSpace(address)
	parsed, err := mail.ParseAddress(address)
	if err != nil || parsed.Address != address || len(address) > 254 ||
		strings.ContainsFunc(address, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return "", ErrInvalidEmail
	}
	return strings.ToLower(address), nil
}

// ValidatePassword checks a new password.
func ValidatePassword(password string) error {
	if n := utf8.RuneCountInString(password); n < 12 || n > 128 || !utf8.ValidString(password) {
		return ErrInvalidPassword
	}
	return nil
}

// NewSessionToken returns a random token for the client.
func NewSessionToken() string {
	token := make([]byte, 32)
	_, _ = rand.Read(token) // never fails
	return base64.RawURLEncoding.EncodeToString(token)
}

// HashToken returns what is stored instead of a session or API key.
func HashToken(token string) [32]byte {
	return sha256.Sum256([]byte(token))
}
