package config_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/adirkuhn/b3core/internal/config"
)

func TestRequire(t *testing.T) {
	t.Setenv("B3CORE_TEST_A", "secret")
	got, err := config.Require("B3CORE_TEST_A")
	if err != nil || got["B3CORE_TEST_A"] != "secret" {
		t.Errorf("Require() = %v, %v", got, err)
	}
}

func TestRequireNamesMissingVariablesWithoutValues(t *testing.T) {
	t.Setenv("B3CORE_TEST_A", "secret")
	t.Setenv("B3CORE_TEST_B", "")
	_, err := config.Require("B3CORE_TEST_A", "B3CORE_TEST_B", "B3CORE_TEST_C")
	if err == nil {
		t.Fatal("Require() error = nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "B3CORE_TEST_B") || !strings.Contains(msg, "B3CORE_TEST_C") || strings.Contains(msg, "secret") {
		t.Errorf("error = %q", msg)
	}
}

func TestList(t *testing.T) {
	if got := config.List(" 10.0.0.0/8, ,::1"); !slices.Equal(got, []string{"10.0.0.0/8", "::1"}) {
		t.Errorf("List() = %q", got)
	}
	if got := config.List(""); len(got) != 0 {
		t.Errorf("List(\"\") = %q", got)
	}
}
