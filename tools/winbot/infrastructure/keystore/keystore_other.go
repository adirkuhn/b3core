//go:build !windows

package keystore

import "errors"

var errWindowsOnly = errors.New("the keys live in the Windows Credential Manager: run the bot on Windows")

// Load reads the key of a provider; only on Windows.
func Load(string) (string, error) { return "", errWindowsOnly }

// Save keeps the key of a provider; only on Windows.
func Save(string) error { return errWindowsOnly }

// Store keeps the key of a provider; only on Windows.
func Store(provider, key string) error {
	if _, err := Check(provider, key); err != nil {
		return err
	}
	return errWindowsOnly
}
