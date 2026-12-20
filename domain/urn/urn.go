// Package urn builds the canonical URIs of entities and events.
package urn

import "github.com/google/uuid"

// Prefix starts every canonical URI.
const Prefix = "urn:b3lab:"

// New returns the canonical URI of an entity identified by a UUID.
func New(kind string, id uuid.UUID) string {
	return Prefix + kind + ":" + id.String()
}
