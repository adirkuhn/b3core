// Package tenancy models the customers that own data on the platform.
package tenancy

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// MaxNameLength is the longest tenant name, in characters.
const MaxNameLength = 200

// ErrInvalidName means that a tenant name is empty, too long or unprintable.
var ErrInvalidName = errors.New("tenancy: invalid tenant name")

// Tenant is an isolated customer of the platform.
type Tenant struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
}

// NewTenant returns a tenant with a new ID.
func NewTenant(name string, at time.Time) (Tenant, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxNameLength ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return Tenant{}, ErrInvalidName
	}
	return Tenant{ID: uuid.Must(uuid.NewV7()), Name: name, CreatedAt: at}, nil
}

// URI returns the canonical URI of the tenant.
func (t Tenant) URI() string {
	return urn.New("tenant", t.ID)
}

// Repository stores tenants in the active transaction.
type Repository interface {
	Create(ctx context.Context, tenant Tenant) error
}

// Queries reads all tenants. It needs the admin role.
type Queries interface {
	// List returns the customers, newest first, after the given ID.
	List(ctx context.Context, before uuid.NullUUID, limit int) ([]Tenant, error)
}
