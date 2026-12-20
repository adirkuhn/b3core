// Package identity contains the use cases for setup, login and sessions.
package identity

import "context"

// PasswordHasher hashes and checks passwords.
type PasswordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
	// Verify takes the same time for an empty hash, which never matches.
	Verify(ctx context.Context, password, hash string) (bool, error)
}

// AttemptLimiter slows down password guessing.
type AttemptLimiter interface {
	// Take counts an attempt and reports whether it is allowed.
	Take(email, address string) bool
	// Reset forgets the attempts for an address after a successful login.
	Reset(email, address string)
}

// SetupToken checks the one-time token of the first run.
type SetupToken interface {
	Matches(token string) bool
}
