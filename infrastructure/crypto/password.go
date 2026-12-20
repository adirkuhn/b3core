// Package crypto protects passwords and secrets.
package crypto

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	saltLength = 16
	keyLength  = 32
)

type argonParams struct {
	memory      uint32 // KiB
	iterations  uint32
	parallelism uint8
}

var currentParams = argonParams{memory: 64 << 10, iterations: 3, parallelism: 2}

var errMalformedHash = errors.New("crypto: malformed password hash")

// PasswordHasher hashes passwords with Argon2id.
type PasswordHasher struct {
	slots chan struct{}
}

// NewPasswordHasher returns a hasher that runs up to limit hashes at a time.
// Each one needs 64 MiB of memory.
func NewPasswordHasher(limit int) *PasswordHasher {
	return &PasswordHasher{slots: make(chan struct{}, limit)}
}

// Hash returns a salted hash that includes its parameters.
func (h *PasswordHasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, saltLength)
	_, _ = rand.Read(salt) // never fails
	key, err := h.derive(ctx, password, salt, currentParams)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		currentParams.memory, currentParams.iterations, currentParams.parallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// Verify reports whether the password matches the hash. An empty hash never
// matches but takes the same time, so that callers do not reveal whether an
// account exists.
func (h *PasswordHasher) Verify(ctx context.Context, password, hash string) (bool, error) {
	if hash == "" {
		_, err := h.derive(ctx, password, make([]byte, saltLength), currentParams)
		return false, err
	}
	params, salt, want, err := parseHash(hash)
	if err != nil {
		return false, err
	}
	got, err := h.derive(ctx, password, salt, params)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func (h *PasswordHasher) derive(ctx context.Context, password string, salt []byte, p argonParams) ([]byte, error) {
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return argon2.IDKey([]byte(password), salt, p.iterations, p.memory, p.parallelism, keyLength), nil
}

func parseHash(hash string) (p argonParams, salt, key []byte, err error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return p, nil, nil, errMalformedHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.iterations, &p.parallelism); err != nil {
		return p, nil, nil, errMalformedHash
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[4])
	key, keyErr := base64.RawStdEncoding.DecodeString(parts[5])
	// The upper limits keep a damaged row from exhausting the memory.
	if saltErr != nil || keyErr != nil || len(salt) < 8 || len(key) != keyLength ||
		p.memory > 256<<10 || p.iterations < 1 || p.iterations > 10 || p.parallelism < 1 || p.parallelism > 8 {
		return p, nil, nil, errMalformedHash
	}
	return p, salt, key, nil
}
