// Package deploy_test checks the production stack.
package deploy_test

import (
	"os"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestReadOnlyServicesHaveATemporaryFolder: the ingest job writes downloads
// to os.TempDir before reading them, which fails on a read-only root.
func TestReadOnlyServicesHaveATemporaryFolder(t *testing.T) {
	data, err := os.ReadFile("compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var stack struct {
		Services map[string]struct {
			ReadOnly bool     `yaml:"read_only"`
			Tmpfs    []string `yaml:"tmpfs"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(data, &stack); err != nil {
		t.Fatal(err)
	}
	if _, ok := stack.Services["ingest"]; !ok {
		t.Fatal("no ingest service")
	}
	for name, s := range stack.Services {
		if s.ReadOnly && !slices.Contains(s.Tmpfs, "/tmp") {
			t.Errorf("%s has a read-only root without a writable /tmp", name)
		}
	}
}
