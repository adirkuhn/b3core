// Package migrations embeds the versioned schema migrations.
package migrations

import "embed"

// FS holds the Goose migration files.
//
//go:embed *.sql
var FS embed.FS
