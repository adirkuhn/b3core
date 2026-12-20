package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
)

// OneTimeToken guards the setup. Its zero value matches nothing.
type OneTimeToken struct {
	hash *[32]byte
}

// NewOneTimeToken returns a guard and the token that opens it.
func NewOneTimeToken() (guard OneTimeToken, token string) {
	token = rand.Text()
	hash := sha256.Sum256([]byte(token))
	return OneTimeToken{hash: &hash}, token
}

// Matches compares in constant time.
func (t OneTimeToken) Matches(token string) bool {
	hash := sha256.Sum256([]byte(token))
	return t.hash != nil && subtle.ConstantTimeCompare(hash[:], t.hash[:]) == 1
}
