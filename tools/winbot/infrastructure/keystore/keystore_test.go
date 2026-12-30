package keystore_test

import (
	"strings"
	"testing"

	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/keystore"
)

func TestCheck(t *testing.T) {
	if k, err := keystore.Check("claude", " sk-ant-abc\n"); err != nil || k != "sk-ant-abc" {
		t.Errorf("Check() = %q, %v", k, err)
	}
	if _, err := keystore.Check("gemini", "AIzaXYZ"); err != nil {
		t.Errorf("gemini key refused: %v", err)
	}
	for _, bad := range [][2]string{{"claude", "abc"}, {"openai", "sk-x"}, {"gemini", ""}, {"gemini", "a b"}} {
		if _, err := keystore.Check(bad[0], bad[1]); err == nil {
			t.Errorf("Check(%q, %q) error = nil", bad[0], bad[1])
		}
	}
}

func TestStoreChecksTheKeyFirst(t *testing.T) {
	err := keystore.Credentials{}.Store("claude", "not-a-key")
	if err == nil || !strings.Contains(err.Error(), "sk-ant-") {
		t.Errorf("Store() error = %v, want the check of the key", err)
	}
}
