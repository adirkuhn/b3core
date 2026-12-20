// Package settings declares what a platform admin can configure at runtime.
package settings

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// SystemTenant owns the settings and all events that belong to no customer.
var SystemTenant = uuid.MustParse("00000000-0000-0000-0000-000000000001")

var (
	// ErrUnknownKey means that no such setting is declared.
	ErrUnknownKey = errors.New("settings: unknown key")
	// ErrInvalidValue means that the value does not fit the setting.
	ErrInvalidValue = errors.New("settings: invalid value")
)

// The declared keys.
const (
	PublicURL          = "app.public_url"
	GoogleClientID     = "google.client_id"
	GoogleClientSecret = "google.client_secret"
)

// Definition declares a setting. All values are text.
type Definition struct {
	Key         string
	Description string
	// Secret values are stored encrypted and never shown again.
	Secret bool
	valid  func(value string) bool
}

var definitions = []Definition{
	{Key: PublicURL, Description: "HTTPS origin under which browsers reach the platform", valid: isOrigin},
	{Key: GoogleClientID, Description: "OAuth client ID for the Google login", valid: isText},
	{Key: GoogleClientSecret, Description: "OAuth client secret for the Google login", Secret: true, valid: isText},
}

// Definitions returns all settings, ordered by key.
func Definitions() []Definition {
	return append([]Definition(nil), definitions...)
}

// Find returns the definition of a key or ErrUnknownKey.
func Find(key string) (Definition, error) {
	for _, d := range definitions {
		if d.Key == key {
			return d, nil
		}
	}
	return Definition{}, ErrUnknownKey
}

// URI returns the canonical URI of the setting.
func (d Definition) URI() string { return urn.Prefix + "setting:" + d.Key }

// Validate returns ErrInvalidValue when the setting cannot have this value.
func (d Definition) Validate(value string) error {
	if !d.valid(value) {
		return ErrInvalidValue
	}
	return nil
}

func isText(value string) bool {
	return value != "" && len(value) <= 2000 && utf8.ValidString(value) && strings.TrimSpace(value) == value &&
		!strings.ContainsFunc(value, unicode.IsControl)
}

func isOrigin(value string) bool {
	u, err := url.Parse(value)
	return err == nil && isText(value) && u.Scheme == "https" && u.Host != "" && u.User == nil && value == "https://"+u.Host
}

// Repository stores the values in the active transaction of the system tenant.
type Repository interface {
	// All returns the stored values by key.
	All(ctx context.Context) (map[string]string, error)
	Save(ctx context.Context, definition Definition, value string) error
	// Delete reports whether the setting had a value.
	Delete(ctx context.Context, key string) (bool, error)
}
