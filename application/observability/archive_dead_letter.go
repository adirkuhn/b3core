package observability

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/observability"
)

// ArchiveDeadLetter closes a failed event without delivering it again.
type ArchiveDeadLetter struct{ resolver resolver }

// NewArchiveDeadLetter wires the use case.
func NewArchiveDeadLetter(
	transactor application.Transactor,
	deadLetters observability.Repository,
	recorder events.Recorder,
	clock application.Clock,
) *ArchiveDeadLetter {
	return &ArchiveDeadLetter{resolver{
		transactor: transactor, deadLetters: deadLetters, recorder: recorder, clock: clock,
		change: observability.DeadLetter.Archive, newEvent: events.NewDeadLetterArchived,
	}}
}

// Execute runs the use case.
func (uc *ArchiveDeadLetter) Execute(ctx context.Context, input DeadLetterInput) error {
	return uc.resolver.execute(ctx, input)
}
