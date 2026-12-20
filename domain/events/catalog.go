package events

import (
	"cmp"
	"slices"
)

// Definition describes an event type. Payload is the zero value of its payload
// struct, whose fields carry `json` and `doc` tags.
type Definition struct {
	Type          string
	SchemaVersion int
	Description   string
	Payload       any
}

var catalog []Definition

// define registers an event type, so that none can be missing in the catalog.
func define(def Definition) Definition {
	catalog = append(catalog, def)
	return def
}

// Catalog returns all event definitions, ordered by type.
func Catalog() []Definition {
	return slices.SortedFunc(slices.Values(catalog), func(a, b Definition) int {
		return cmp.Compare(a.Type, b.Type)
	})
}
