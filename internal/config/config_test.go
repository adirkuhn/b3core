package config_test

import (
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
