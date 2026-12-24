package identity

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// MaxAPIKeys is how many valid keys a user can have.
const MaxAPIKeys = 10

var (
	// ErrInvalidAPIKey means that the name, access or lifetime is not allowed.
	ErrInvalidAPIKey = errors.New("identity: invalid API key")
	// ErrTooManyAPIKeys means that the user has MaxAPIKeys valid keys.
	ErrTooManyAPIKeys = errors.New("identity: too many API keys")
	// ErrAPIKeyNotFound means that the user cannot reach such a key.
	ErrAPIKeyNotFound = errors.New("identity: API key not found")
)

// Access says what a key may do.
type Access string

// The kinds of access.
const (
	ReadAccess  Access = "read"
	WriteAccess Access = "write"
	// RealtimeAccess may only send the bars of a MetaTrader 5 and read the
	// shares to send.
	RealtimeAccess Access = "realtime"
)

// tokenPrefix helps people and secret scanners to recognise a leaked key.
const tokenPrefix = "b3k_"

var apiKeyToken = regexp.MustCompile(`^` + tokenPrefix + `[A-Za-z0-9_-]{43}$`)

// APIKey lets a program act as a user.
type APIKey struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	UserID   uuid.UUID
	// Email is the address of the user.
	Email string
	Name  string
	// Hint is the start of the token. It is too short to guess the rest.
	Hint       string
	TokenHash  [32]byte
	Access     Access
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt *time.Time
}

// URI returns the canonical URI of the key.
func (k APIKey) URI() string { return urn.New("api-key", k.ID) }

// KeyUse is what a token stands for.
type KeyUse struct {
	Identity   Identity
	KeyID      uuid.UUID
	Access     Access
	LastUsedAt *time.Time
}

// NewAPIKey returns a key and its token, which only the user may keep.
func NewAPIKey(user Identity, name string, access Access, days int, now time.Time) (APIKey, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) ||
		access != ReadAccess && access != WriteAccess && access != RealtimeAccess || days < 1 || days > 365 {
		return APIKey{}, "", ErrInvalidAPIKey
	}
	token := tokenPrefix + NewSessionToken()
	return APIKey{ID: uuid.Must(uuid.NewV7()), TenantID: user.TenantID, UserID: user.UserID, Email: user.Email, Name: name,
		Hint: token[:len(tokenPrefix)+8], TokenHash: HashToken(token), Access: access, CreatedAt: now, ExpiresAt: now.AddDate(0, 0, days)}, token, nil
}

// IsAPIKeyToken reports whether the text looks like a token.
func IsAPIKeyToken(text string) bool { return apiKeyToken.MatchString(text) }

// Page is a part of a list, newest first.
type Page struct {
	// Before is the ID after which the page starts.
	Before uuid.NullUUID
	Limit  int
}

// APIKeys stores keys in the active tenant transaction.
type APIKeys interface {
	Create(ctx context.Context, key APIKey) error
	// CountValid blocks other new keys of the user until the transaction ends.
	CountValid(ctx context.Context, userID uuid.UUID, now time.Time) (int, error)
	// List returns the keys of one user, or of the tenant without a user.
	List(ctx context.Context, ofUser uuid.NullUUID, page Page) ([]APIKey, error)
	// Delete reports whether the key existed. It is limited like List.
	Delete(ctx context.Context, id uuid.UUID, ofUser uuid.NullUUID) (bool, error)
	Touch(ctx context.Context, id uuid.UUID, at time.Time) error
}

// KeyDirectory finds keys before their tenant is known.
type KeyDirectory interface {
	// IdentityByAPIKey returns false when there is no valid key.
	IdentityByAPIKey(ctx context.Context, tokenHash [32]byte) (KeyUse, bool, error)
}

// Members stores the users of the active tenant.
type Members interface {
	// Create returns ErrEmailTaken when another user has the address.
	Create(ctx context.Context, user User) error
	List(ctx context.Context, page Page) ([]User, error)
	// RemoveMember reports whether there was such a member. It ignores owners.
	RemoveMember(ctx context.Context, id uuid.UUID) (bool, error)
	SetPassword(ctx context.Context, userID uuid.UUID, hash string) error
	EndOtherSessions(ctx context.Context, userID uuid.UUID, keep [32]byte) error
}
