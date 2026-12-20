package observability

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/observability"
)

// RetryDeadLetter asks for another delivery of a failed event. A consumer of
// the recorded event sends it again.
type RetryDeadLetter struct{ resolver resolver }

// NewRetryDeadLetter wires the use case.
func NewRetryDeadLetter(
	transactor application.Transactor,
	deadLetters observability.Repository,
	recorder events.Recorder,
	clock application.Clock,
) *RetryDeadLetter {
	return &RetryDeadLetter{resolver{
		transactor: transactor, deadLetters: deadLetters, recorder: recorder, clock: clock,
		change: observability.DeadLetter.Retry, newEvent: events.NewDeadLetterRetried,
	}}
}

// Execute runs the use case.
func (uc *RetryDeadLetter) Execute(ctx context.Context, input DeadLetterInput) error {
	return uc.resolver.execute(ctx, input)
}
