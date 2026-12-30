// Package keystore keeps the API keys of the AI providers in the Windows
// Credential Manager, never in a file or on the command line.
package keystore

import (
	"errors"
	"fmt"
	"strings"
)

// Providers whose keys can be kept.
var Providers = map[string]string{"claude": "winbot anthropic", "gemini": "winbot gemini"}

// ErrNoKey means no key was saved for the provider.
var ErrNoKey = errors.New("no key saved: run winbot save-key")

// maxKey bounds a key.
const maxKey = 512

// Check refuses what cannot be an API key.
func Check(provider, key string) (string, error) {
	if _, ok := Providers[provider]; !ok {
		return "", fmt.Errorf("provider %q: use claude or gemini", provider)
	}
	key = strings.TrimSpace(key)
	if key == "" || len(key) > maxKey || strings.ContainsAny(key, " \t\r\n") {
		return "", errors.New("that does not look like an API key")
	}
	if provider == "claude" && !strings.HasPrefix(key, "sk-ant-") {
		return "", errors.New("an Anthropic API key starts with sk-ant-")
	}
	return key, nil
}

// Credentials is the Credential Manager as the app uses it.
type Credentials struct{}

// Has tells whether a key of the provider is saved.
func (Credentials) Has(provider string) bool {
	_, err := Load(provider)
	return err == nil
}

// Store checks and keeps the key of a provider.
func (Credentials) Store(provider, key string) error { return Store(provider, key) }
