package strategy

import (
	"context"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// CreateCustomStrategy builds a strategy from leg templates.
type CreateCustomStrategy struct {
	transactor application.Transactor
	customs    strategy.CustomStrategies
	recorder   events.Recorder
	clock      application.Clock
}

// NewCreateCustomStrategy wires the use case.
func NewCreateCustomStrategy(transactor application.Transactor, customs strategy.CustomStrategies, recorder events.Recorder,
	clock application.Clock) *CreateCustomStrategy {
	return &CreateCustomStrategy{transactor, customs, recorder, clock}
}

// Execute returns strategy.ErrInvalidCustom for a bad template and
// strategy.ErrTooManyCustom past the limit.
func (uc *CreateCustomStrategy) Execute(ctx context.Context, input CustomStrategyInput) (strategy.CustomStrategy, error) {
	now := uc.clock.Now()
	id := uuid.Must(uuid.NewV7())
	c := input.apply(strategy.CustomStrategy{ID: id, Key: strategy.NewCustomKey(uuid.New()), CreatedAt: now, UpdatedAt: now})
	if err := c.Check(); err != nil {
		return strategy.CustomStrategy{}, err
	}
	event, err := events.NewCustomStrategyCreated(settings.SystemTenant, customPayload(c), input.Origin, now)
	if err != nil {
		return strategy.CustomStrategy{}, err
	}
	err = uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		all, err := uc.customs.List(ctx)
		if err != nil {
			return err
		}
		if len(all) >= strategy.MaxCustomStrategies {
			return strategy.ErrTooManyCustom
		}
		if err := uc.customs.Save(ctx, c); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
	if err != nil {
		return strategy.CustomStrategy{}, err
	}
	return c, nil
}
