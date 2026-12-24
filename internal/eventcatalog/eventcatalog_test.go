package eventcatalog_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/internal/eventcatalog"
)

func TestRender(t *testing.T) {
	type payload struct {
		AssetID uuid.UUID      `json:"asset_id" doc:"The asset"`
		Count   int            `json:"count,omitempty" doc:"Rows imported"`
		Skipped map[string]int `json:"skipped" doc:"Rows left out"`
		Level   float64        `json:"level" doc:"A price"`
	}
	got, err := eventcatalog.Render([]events.Definition{{
		Type: "market.asset.imported", SchemaVersion: 2, Description: "An asset was imported.", Payload: payload{},
	}})
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	for _, want := range []string{
		"go run ./cmd/eventcatalog",
		"## `market.asset.imported`",
		"An asset was imported.",
		"b3lab.events.market.asset.imported",
		"Schema version: 2",
		"| `asset_id` | uuid | The asset |",
		"| `count` | integer | Rows imported |",
		"| `skipped` | object of integer | Rows left out |",
		"| `level` | number | A price |",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

func TestRenderRejectsUnknownFieldTypes(t *testing.T) {
	type payload struct {
		Ratio complex128 `json:"ratio" doc:"Unsupported"`
	}
	if _, err := eventcatalog.Render([]events.Definition{{Type: "a.b.c", Payload: payload{}}}); err == nil {
		t.Error("Render() error = nil, want an unsupported type error")
	}
}

func TestDocumentationIsCurrent(t *testing.T) {
	want, err := eventcatalog.Render(events.Catalog())
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../docs/events.md")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("docs/events.md is stale. Run: go run ./cmd/eventcatalog")
	}
}
