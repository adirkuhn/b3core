package portfolio

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

var (
	// ErrUnknownFile means that the file is neither export of B3.
	ErrUnknownFile = errors.New("portfolio: not an export of the investor area")
	// ErrFileTooBig means that the file, or what it expands to, is beyond the limits.
	ErrFileTooBig = errors.New("portfolio: file too big")
	// ErrTooManyImports means that the user has as many imports as allowed.
	ErrTooManyImports = errors.New("portfolio: too many imports")
	// ErrNotFound means that the user has no such import.
	ErrNotFound = errors.New("portfolio: import not found")
	// ErrDuplicateFile means that the user imported this file before.
	ErrDuplicateFile = errors.New("portfolio: file imported before")
)

// FileKind tells which export a file is.
type FileKind string

// The exports.
const (
	// Trades is the "Negociação" export: purchases and sales.
	Trades FileKind = "trades"
	// Movements is the "Movimentação" export: income and corporate events.
	// Its settlements repeat the trades and are left out.
	Movements FileKind = "movements"
)

// Line is a movement read from a row of a file, counting from one.
type Line struct {
	Row int
	Movement
}

// SkipReason tells why a row was left out.
type SkipReason string

// The reasons.
const (
	// NotAShare is a row of options, futures or another market.
	NotAShare SkipReason = "not_a_share"
	// Settlement repeats a trade of the "Negociação" export.
	Settlement SkipReason = "settlement"
	// Unhandled is an event that the consolidation does not apply.
	Unhandled SkipReason = "unhandled"
	// Unreadable is a row with a missing or invalid value.
	Unreadable SkipReason = "unreadable"
)

// Skipped is a row that was left out.
type Skipped struct {
	Row    int
	Reason SkipReason
	// Detail names the movement as the file does, for unhandled ones.
	Detail string
}

// Export is what a file holds.
type Export struct {
	Kind    FileKind
	Lines   []Line
	Skipped []Skipped
}

// Keyed is a movement with a key that is the same in every file that has it.
type Keyed struct {
	Line
	Key string
}

// Keyed numbers equal movements in their order, so that two equal purchases
// on a day stay two, while a file that overlaps an earlier one adds only
// what is new.
func (e Export) Keyed() []Keyed {
	seen := map[string]int{}
	out := make([]Keyed, len(e.Lines))
	for i, l := range e.Lines {
		content := fmt.Sprintf("%s|%s|%s|%s|%d|%d|%d", e.Kind, l.Date.Format(time.DateOnly), l.Ticker, l.Kind, l.Quantity, l.Price, l.Value)
		seen[content]++
		sum := sha256.Sum256(fmt.Appendf(nil, "%s|%d", content, seen[content]))
		out[i] = Keyed{Line: l, Key: hex.EncodeToString(sum[:])}
	}
	return out
}

// Import is a file that a user imported.
type Import struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	Kind     FileKind
	FileName string
	// Hash identifies the content, so that a file is imported once.
	Hash string
	Rows int
	// Added counts the movements that were new, and Skipped the rows left out.
	Added     int
	Skipped   int
	FirstDay  *time.Time
	LastDay   *time.Time
	CreatedAt time.Time
}

// URI returns the canonical URI.
func (i Import) URI() string { return urn.New("portfolio-import", i.ID) }

// HashOf identifies the content of a file.
func HashOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// Filter selects a page, newest first.
type Filter struct {
	Before uuid.NullUUID
	Limit  int
}

// Stored is a movement as it was kept.
type Stored struct {
	ID       uuid.UUID
	ImportID uuid.UUID
	Movement
}

// Store keeps the imports and movements of users in the active transaction
// of a tenant.
type Store interface {
	// CountImports counts the imports of a user.
	CountImports(ctx context.Context, userID uuid.UUID) (int, error)
	// AddImport returns ErrDuplicateFile for a file the user imported before.
	AddImport(ctx context.Context, tenantID uuid.UUID, i Import) error
	// AddMovements keeps the movements whose keys are new and returns how many.
	AddMovements(ctx context.Context, tenantID, userID, importID uuid.UUID, moves []Keyed) (int, error)
	// SetAdded records how many movements an import added.
	SetAdded(ctx context.Context, userID, importID uuid.UUID, added int) error
	Imports(ctx context.Context, userID uuid.UUID, filter Filter) ([]Import, error)
	// DeleteImport removes an import with its movements, or returns ErrNotFound.
	DeleteImport(ctx context.Context, userID, id uuid.UUID) (Import, error)
	// AllMovements returns every movement of a user, to consolidate.
	AllMovements(ctx context.Context, userID uuid.UUID) ([]Stored, error)
	// Movements returns a page of the movements of a ticker, newest first.
	Movements(ctx context.Context, userID uuid.UUID, ticker string, filter Filter) ([]Stored, error)
}
