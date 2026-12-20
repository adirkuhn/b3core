package identity_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/adirkuhn/b3core/domain/identity"
)

func TestNormalizeEmail(t *testing.T) {
	if got, err := identity.NormalizeEmail(" Ana.Silva@Example.COM "); got != "ana.silva@example.com" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	for _, bad := range []string{"", "ana", "ana@", "Ana <ana@example.com>", "a b@example.com", "ana@example.com\n.evil",
		"ána@example.com", strings.Repeat("a", 250) + "@example.com"} {
		if _, err := identity.NormalizeEmail(bad); !errors.Is(err, identity.ErrInvalidEmail) {
			t.Errorf("NormalizeEmail(%q) error = %v", bad, err)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	for password, valid := range map[string]bool{
		strings.Repeat("ç", 12): true, strings.Repeat("a", 128): true,
		strings.Repeat("a", 11): false, strings.Repeat("a", 129): false, strings.Repeat("a", 12) + "\xff": false,
	} {
		if err := identity.ValidatePassword(password); (err == nil) != valid || err != nil && !errors.Is(err, identity.ErrInvalidPassword) {
			t.Errorf("ValidatePassword(%d bytes) = %v, want valid = %v", len(password), err, valid)
		}
	}
}

func TestSessionToken(t *testing.T) {
	a, b := identity.NewSessionToken(), identity.NewSessionToken()
	if len(a) != 43 || a == b { // 256 bits in unpadded base64
		t.Errorf("tokens = %q, %q", a, b)
	}
	if identity.HashSessionToken(a) == identity.HashSessionToken(b) || identity.HashSessionToken(a) != identity.HashSessionToken(a) {
		t.Error("hash is not a function of the token")
	}
}
