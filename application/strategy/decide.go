package strategy

import (
	"context"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// Ignore records that the user passes on a suggestion.
type Ignore struct {
	transactor  application.Transactor
	suggestions strategy.Suggestions
	recorder    events.Recorder
	clock       application.Clock
}

// NewIgnore wires the use case.
func NewIgnore(transactor application.Transactor, suggestions strategy.Suggestions, recorder events.Recorder, clock application.Clock) *Ignore {
	return &Ignore{transactor, suggestions, recorder, clock}
}

// Execute returns ErrNotFound, or ErrNotOpen after an earlier decision.
func (uc *Ignore) Execute(ctx context.Context, user identity.Identity, id uuid.UUID, origin events.Origin) error {
	return uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		s, err := uc.suggestions.Find(ctx, user.UserID, id)
		if err != nil {
			return err
		}
		if err := uc.suggestions.Decide(ctx, user.UserID, id, strategy.Ignored); err != nil {
			return err
		}
		event, err := events.NewSuggestionIgnored(user.TenantID, payloadOf(s), origin, uc.clock.Now())
		if err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
}

// Browse reads the suggestions of a user.
type Browse struct {
	transactor  application.Transactor
	suggestions strategy.Suggestions
}

// NewBrowse wires the use case.
func NewBrowse(transactor application.Transactor, suggestions strategy.Suggestions) *Browse {
	return &Browse{transactor, suggestions}
}

// List returns a page of suggestions.
func (uc *Browse) List(ctx context.Context, user identity.Identity, filter strategy.Filter) (found []strategy.Suggestion, err error) {
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		found, err = uc.suggestions.List(ctx, user.UserID, filter)
		return err
	})
	return found, err
}

// Find returns one suggestion or ErrNotFound.
func (uc *Browse) Find(ctx context.Context, user identity.Identity, id uuid.UUID) (found strategy.Suggestion, err error) {
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		found, err = uc.suggestions.Find(ctx, user.UserID, id)
		return err
	})
	return found, err
}
