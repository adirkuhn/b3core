package identity_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/identity"
)

func TestNewAPIKey(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	user := identity.Identity{UserID: uuid.New(), TenantID: uuid.New(), Email: "ana@example.com"}
	key, token, err := identity.NewAPIKey(user, " Sheet ", identity.ReadAccess, 90, now)
	if err != nil {
		t.Fatal(err)
	}
	if !identity.IsAPIKeyToken(token) || key.TokenHash != identity.HashToken(token) || !strings.HasPrefix(token, key.Hint) || len(key.Hint) != 12 {
		t.Errorf("token %q does not belong to %+v", token, key)
	}
	if key.Name != "Sheet" || key.UserID != user.UserID || key.TenantID != user.TenantID || !key.ExpiresAt.Equal(now.AddDate(0, 0, 90)) {
		t.Errorf("key = %+v", key)
	}
	if _, other, _ := identity.NewAPIKey(user, "Sheet", identity.ReadAccess, 90, now); other == token {
		t.Error("two keys have the same token")
	}
}

func TestARealtimeKeyIsAKind(t *testing.T) {
	if _, _, err := identity.NewAPIKey(identity.Identity{}, "MT5", identity.RealtimeAccess, 365, time.Now()); err != nil {
		t.Errorf("a realtime key: %v", err)
	}
}

func TestInvalidAPIKeys(t *testing.T) {
	for name, tt := range map[string]struct {
		name   string
		access identity.Access
		days   int
	}{
		"no name":         {" ", identity.ReadAccess, 1},
		"long name":       {strings.Repeat("x", 101), identity.ReadAccess, 1},
		"control":         {"a\nb", identity.ReadAccess, 1},
		"unknown access":  {"a", "admin", 1},
		"never valid":     {"a", identity.ReadAccess, 0},
		"almost for ever": {"a", identity.ReadAccess, 366},
	} {
		if _, _, err := identity.NewAPIKey(identity.Identity{}, tt.name, tt.access, tt.days, time.Now()); !errors.Is(err, identity.ErrInvalidAPIKey) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func TestIsAPIKeyToken(t *testing.T) {
	for _, text := range []string{"", "b3k_", "b3k_short", strings.Repeat("x", 47), "b3k_" + strings.Repeat("=", 43)} {
		if identity.IsAPIKeyToken(text) {
			t.Errorf("%q was accepted", text)
		}
	}
}
