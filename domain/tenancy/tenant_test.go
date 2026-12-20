package tenancy_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/tenancy"
)

func TestNewTenant(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for input, want := range map[string]string{
		"  Ações Ltda ":          "Ações Ltda",
		strings.Repeat("ç", 200): strings.Repeat("ç", 200),
	} {
		got, err := tenancy.NewTenant(input, at)
		if err != nil {
			t.Fatalf("NewTenant(%q) error = %v", input, err)
		}
		if got.Name != want || !got.CreatedAt.Equal(at) || got.ID.Version() != 7 {
			t.Errorf("NewTenant(%q) = %+v", input, got)
		}
		if got.URI() != "urn:b3lab:tenant:"+got.ID.String() {
			t.Errorf("URI() = %q", got.URI())
		}
	}
}

func TestNewTenantRejectsInvalidNames(t *testing.T) {
	for name, input := range map[string]string{
		"empty":         "",
		"blank":         " \t ",
		"too long":      strings.Repeat("a", 201),
		"control char":  "a\x00b",
		"invalid UTF-8": "a\xff",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := tenancy.NewTenant(input, time.Now()); !errors.Is(err, tenancy.ErrInvalidName) {
				t.Errorf("error = %v, want ErrInvalidName", err)
			}
		})
	}
}
