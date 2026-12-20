package market

import (
	"context"
	"time"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// ReferenceSource delivers what a file of B3 says about options, with the
// number of versions, or market.ErrNotPublished.
type ReferenceSource interface {
	OptionReferences(ctx context.Context, file market.ReferenceFile, date time.Time) ([]market.OptionReference, int, error)
}

// ImportOptionReferences stores one file of B3 about options for a session.
type ImportOptionReferences struct {
	file   market.ReferenceFile
	source ReferenceSource
	store  Store
}

// NewImportOptionReferences wires the use case for one file.
func NewImportOptionReferences(file market.ReferenceFile, source ReferenceSource, store Store) *ImportOptionReferences {
	return &ImportOptionReferences{file, source, store}
}

// Execute returns the number of options that the file matched.
func (uc *ImportOptionReferences) Execute(ctx context.Context, input ImportInput) (int, error) {
	refs, versions, err := uc.source.OptionReferences(ctx, uc.file, input.Date)
	if err != nil {
		return 0, err
	}
	var stored int
	err = uc.store.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		if stored, err = uc.store.Writer.SaveReferences(ctx, uc.file, input.Date, refs, versions); err != nil {
			return err
		}
		event, err := events.NewB3FileImported(settings.SystemTenant, string(uc.file), input.Date, stored, versions,
			input.Origin, uc.store.Clock.Now())
		if err != nil {
			return err
		}
		return uc.store.Recorder.Record(ctx, event)
	})
	return stored, err
}
