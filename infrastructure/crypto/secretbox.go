package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
)

// ErrDecrypt means that a secret was changed, moved or encrypted with another
// key.
var ErrDecrypt = errors.New("crypto: cannot decrypt secret")

// SecretBox encrypts secrets with AES-256-GCM.
type SecretBox struct {
	aead cipher.AEAD
}

// NewSecretBox returns a box for a base64 encoded key of 32 bytes.
func NewSecretBox(masterKey string) (*SecretBox, error) {
	key, err := base64.StdEncoding.DecodeString(masterKey)
	if err != nil || len(key) != 32 {
		return nil, errors.New("crypto: the master key must be 32 bytes in base64")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &SecretBox{aead: aead}, nil
}

// Seal encrypts a secret. It can only be opened under the same name.
func (b *SecretBox) Seal(name string, secret []byte) []byte {
	return b.aead.Seal(nil, nil, secret, []byte(name))
}

// Open decrypts what Seal returned.
func (b *SecretBox) Open(name string, sealed []byte) ([]byte, error) {
	secret, err := b.aead.Open(nil, nil, sealed, []byte(name))
	if err != nil {
		return nil, ErrDecrypt
	}
	return secret, nil
}
