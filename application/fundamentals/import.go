// Package fundamentals contains the use cases of the screener: the import
// of the open data of the CVM and the screen of shares.
package fundamentals

import (
	"context"
	"errors"
	"fmt"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/domain/settings"
)

// Document is a kind of archive of the CVM.
type Document string

// The documents.
const (
	// Register is the FCA: companies, sectors and tickers.
	Register Document = "fca"
	// Yearly is the DFP, the statements of a fiscal year.
	Yearly Document = "dfp"
	// Quarterly is the ITR, the statements of the quarters of a year.
	Quarterly Document = "itr"
)

// Archive is the file of a document for a year.
type Archive struct {
	Document Document
	Year     int
}

// Name returns the name of the archive without its extension.
func (a Archive) Name() string { return fmt.Sprintf("%s_cia_aberta_%d", a.Document, a.Year) }

// Source reads the archives. Stamp names their version and returns
// fundamentals.ErrNotPublished for one that does not exist.
type Source interface {
	Stamp(ctx context.Context, a Archive) (string, error)
	Statements(ctx context.Context, a Archive) (fundamentals.Statements, error)
	Register(ctx context.Context, a Archive) ([]fundamentals.Company, error)
}

// Store keeps what the archives hold, and the version of each archive read.
type Store interface {
	Stamps(ctx context.Context) (map[string]string, error)
	SaveRegister(ctx context.Context, companies []fundamentals.Company) (int, error)
	SaveStatements(ctx context.Context, s fundamentals.Statements) (int, error)
	SetStamp(ctx context.Context, name, stamp string) error
}

// The first archives of the open data of the CVM. The DFP of 2010 also holds
// the figures of 2009.
const (
	FirstYearly    = 2010
	FirstQuarterly = 2011
)

// Import stores the archives of the CVM that changed since the last run.
type Import struct {
	tx       application.Transactor
	source   Source
	store    Store
	recorder events.Recorder
	clock    application.Clock
}

// NewImport wires the use case.
func NewImport(tx application.Transactor, source Source, store Store, recorder events.Recorder, clock application.Clock) *Import {
	return &Import{tx, source, store, recorder, clock}
}

// Execute reads the register of the year of the date, or of the year
// before while it is not published, then every yearly and quarterly archive
// from that year back to the first, the newest first, so that the screener
// works early in a long first run. Only the newest register is read: an old
// one would replace the names and tickers of today. Archives unchanged since
// the last run are not read again. It returns the number of records stored.
func (uc *Import) Execute(ctx context.Context, input market.ImportInput) (int, error) {
	var stamps map[string]string
	if err := uc.tx.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		stamps, err = uc.store.Stamps(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	year := input.Date.Year()
	total := 0
	register, err := uc.archive(ctx, Archive{Register, year}, stamps, input.Origin)
	if errors.Is(err, fundamentals.ErrNotPublished) {
		register, err = uc.archive(ctx, Archive{Register, year - 1}, stamps, input.Origin)
	}
	if err != nil && !errors.Is(err, fundamentals.ErrNotPublished) {
		return 0, err
	}
	total += register
	var archives []Archive
	for y := year; y >= FirstYearly; y-- {
		archives = append(archives, Archive{Yearly, y})
		if y >= FirstQuarterly {
			archives = append(archives, Archive{Quarterly, y})
		}
	}
	for _, a := range archives {
		n, err := uc.archive(ctx, a, stamps, input.Origin)
		total += n
		if err != nil && !errors.Is(err, fundamentals.ErrNotPublished) {
			return total, err
		}
	}
	return total, nil
}

// archive stores one archive, unless it is as it was at the last run.
func (uc *Import) archive(ctx context.Context, a Archive, stamps map[string]string, origin events.Origin) (int, error) {
	stamp, err := uc.source.Stamp(ctx, a)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", a.Name(), err)
	}
	if stamps[a.Name()] == stamp {
		return 0, nil
	}
	var save func(ctx context.Context) (int, error)
	if a.Document == Register {
		companies, err := uc.source.Register(ctx, a)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", a.Name(), err)
		}
		save = func(ctx context.Context) (int, error) { return uc.store.SaveRegister(ctx, companies) }
	} else {
		statements, err := uc.source.Statements(ctx, a)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", a.Name(), err)
		}
		save = func(ctx context.Context) (int, error) { return uc.store.SaveStatements(ctx, statements) }
	}
	var n int
	err = uc.tx.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		if n, err = save(ctx); err != nil {
			return err
		}
		if err := uc.store.SetStamp(ctx, a.Name(), stamp); err != nil {
			return err
		}
		event, err := events.NewFundamentalsImported(settings.SystemTenant, a.Name(), n, origin, uc.clock.Now())
		if err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", a.Name(), err)
	}
	stamps[a.Name()] = stamp
	return n, nil
}
