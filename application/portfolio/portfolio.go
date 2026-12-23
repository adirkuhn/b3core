// Package portfolio contains the use cases of the portfolio consolidated
// from the exports of the investor area of B3.
package portfolio

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/portfolio"
)

// Deps groups what the use cases that change imports need.
type Deps struct {
	Transactor application.Transactor
	Store      portfolio.Store
	Recorder   events.Recorder
	Clock      application.Clock
}

// Reader reads an export. It returns portfolio.ErrUnknownFile, or another
// error of its own, for a file that is not one.
type Reader interface {
	Read(content []byte) (portfolio.Export, error)
}

// ImportInput is a file that a user sent.
type ImportInput struct {
	User     identity.Identity
	FileName string
	Content  []byte
	Origin   events.Origin
}

// Imported is the import with the rows that were left out.
type Imported struct {
	portfolio.Import
	SkippedRows []portfolio.Skipped
}

// MaxImports bounds the files a user keeps: years of monthly exports.
const MaxImports = 200

// ImportFile reads an export and keeps the movements that are new.
type ImportFile struct {
	deps   Deps
	reader Reader
}

// NewImportFile wires the use case.
func NewImportFile(deps Deps, reader Reader) *ImportFile { return &ImportFile{deps, reader} }

// Execute returns the reader's error for a file that is not an export, and
// portfolio.ErrDuplicateFile for a file imported before.
func (uc *ImportFile) Execute(ctx context.Context, input ImportInput) (Imported, error) {
	export, err := uc.reader.Read(input.Content)
	if err != nil {
		return Imported{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Imported{}, fmt.Errorf("import id: %w", err)
	}
	now := uc.deps.Clock.Now()
	imported := Imported{
		Import: portfolio.Import{
			ID: id, UserID: input.User.UserID, Kind: export.Kind, FileName: input.FileName,
			Hash: portfolio.HashOf(input.Content), Rows: len(export.Lines) + len(export.Skipped),
			Skipped: len(export.Skipped), CreatedAt: now,
		},
		SkippedRows: export.Skipped,
	}
	imported.FirstDay, imported.LastDay = span(export.Lines)
	err = uc.deps.Transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) error {
		n, err := uc.deps.Store.CountImports(ctx, input.User.UserID)
		if err != nil {
			return err
		}
		if n >= MaxImports {
			return portfolio.ErrTooManyImports
		}
		if err := uc.deps.Store.AddImport(ctx, input.User.TenantID, imported.Import); err != nil {
			return err
		}
		added, err := uc.deps.Store.AddMovements(ctx, input.User.TenantID, input.User.UserID, id, export.Keyed())
		if err != nil {
			return err
		}
		imported.Added = added
		if err := uc.deps.Store.SetAdded(ctx, input.User.UserID, id, added); err != nil {
			return err
		}
		event, err := events.NewPortfolioImportCompleted(input.User.TenantID, payloadOf(imported.Import), input.Origin, now)
		if err != nil {
			return err
		}
		return uc.deps.Recorder.Record(ctx, event)
	})
	if err != nil {
		return Imported{}, err
	}
	return imported, nil
}

func span(lines []portfolio.Line) (first, last *time.Time) {
	for _, l := range lines {
		d := l.Date
		if first == nil || d.Before(*first) {
			first = &d
		}
		if last == nil || d.After(*last) {
			last = &d
		}
	}
	return first, last
}

func payloadOf(i portfolio.Import) events.PortfolioImportPayload {
	return events.PortfolioImportPayload{ImportID: i.ID, Kind: string(i.Kind), Rows: i.Rows, Added: i.Added, Skipped: i.Skipped}
}

// DeleteImportInput names an import.
type DeleteImportInput struct {
	User     identity.Identity
	ImportID uuid.UUID
	Origin   events.Origin
}

// DeleteImport removes an import with the movements it added.
type DeleteImport struct{ deps Deps }

// NewDeleteImport wires the use case.
func NewDeleteImport(deps Deps) *DeleteImport { return &DeleteImport{deps} }

// Execute returns portfolio.ErrNotFound for an import the user does not have.
func (uc *DeleteImport) Execute(ctx context.Context, input DeleteImportInput) error {
	return uc.deps.Transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) error {
		removed, err := uc.deps.Store.DeleteImport(ctx, input.User.UserID, input.ImportID)
		if err != nil {
			return err
		}
		event, err := events.NewPortfolioImportDeleted(input.User.TenantID, payloadOf(removed), input.Origin, uc.deps.Clock.Now())
		if err != nil {
			return err
		}
		return uc.deps.Recorder.Record(ctx, event)
	})
}

// Close is the last stored close of a share.
type Close struct {
	Price portfolio.Price
	Day   time.Time
}

// Closes reads the last stored closes of shares.
type Closes interface {
	ShareCloses(ctx context.Context, tickers []string) (map[string]Close, error)
}

// Holding is a position with the last close of its share, when there is one.
type Holding struct {
	portfolio.Position
	Last *Close
}

// Open returns the result of the shares held at the last close.
func (h Holding) Open() (portfolio.Money, bool) {
	if h.Last == nil || h.Quantity == 0 {
		return 0, false
	}
	return portfolio.Money(h.Quantity*int64(h.Last.Price)) - h.Cost, true
}

// Browse reads the consolidated portfolio of a user.
type Browse struct {
	tx     application.Transactor
	store  portfolio.Store
	closes Closes
}

// NewBrowse wires the queries.
func NewBrowse(tx application.Transactor, store portfolio.Store, closes Closes) *Browse {
	return &Browse{tx, store, closes}
}

// Consolidated returns one holding per ticker that the user's files name,
// sorted by ticker.
func (b *Browse) Consolidated(ctx context.Context, user identity.Identity) ([]Holding, error) {
	var out []Holding
	err := b.tx.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		stored, err := b.store.AllMovements(ctx, user.UserID)
		if err != nil {
			return err
		}
		moves := make([]portfolio.Movement, len(stored))
		for i, s := range stored {
			moves[i] = s.Movement
		}
		positions := portfolio.Consolidate(moves)
		var held []string
		for _, p := range positions {
			if p.Quantity > 0 {
				held = append(held, p.Ticker)
			}
		}
		closes := map[string]Close{}
		if len(held) > 0 {
			if closes, err = b.closes.ShareCloses(ctx, held); err != nil {
				return err
			}
		}
		out = make([]Holding, len(positions))
		for i, p := range positions {
			out[i] = Holding{Position: p}
			if c, ok := closes[p.Ticker]; ok && slices.Contains(held, p.Ticker) {
				out[i].Last = &c
			}
		}
		return nil
	})
	return out, err
}

// Imports returns a page of the user's imports, newest first.
func (b *Browse) Imports(ctx context.Context, user identity.Identity, filter portfolio.Filter) ([]portfolio.Import, error) {
	var out []portfolio.Import
	err := b.tx.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		out, err = b.store.Imports(ctx, user.UserID, filter)
		return err
	})
	return out, err
}

// Movements returns a page of the movements of a ticker, newest first.
func (b *Browse) Movements(ctx context.Context, user identity.Identity, ticker string, filter portfolio.Filter) ([]portfolio.Stored, error) {
	var out []portfolio.Stored
	err := b.tx.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		out, err = b.store.Movements(ctx, user.UserID, ticker, filter)
		return err
	})
	return out, err
}
