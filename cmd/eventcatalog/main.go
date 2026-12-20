// Command eventcatalog writes docs/events.md. Run it from the repository root.
package main

import (
	"log"
	"os"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/internal/eventcatalog"
)

func main() {
	doc, err := eventcatalog.Render(events.Catalog())
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("docs/events.md", doc, 0o644); err != nil {
		log.Fatal(err)
	}
}
