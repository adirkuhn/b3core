package strategy

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// DeleteCustomStrategy removes a strategy an admin built. Ideas, trades and
// scenarios already made keep their legs and its key.
type DeleteCustomStrategy struct {
	transactor application.Transactor
	customs    strategy.CustomStrategies
	recorder   events.Recorder
	clock      application.Clock
}

// NewDeleteCustomStrategy wires the use case.
func NewDeleteCustomStrategy(transactor application.Transactor, customs strategy.CustomStrategies, recorder events.Recorder,
	clock application.Clock) *DeleteCustomStrategy {
	return &DeleteCustomStrategy{transactor, customs, recorder, clock}
}

// Execute returns strategy.ErrBuiltIn for a strategy of the engine and
// strategy.ErrCustomNotFound.
func (uc *DeleteCustomStrategy) Execute(ctx context.Context, key strategy.Structure, origin events.Origin) error {
	if err := custom(key); err != nil {
		return err
	}
	return uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		c, err := uc.customs.Get(ctx, key)
		if err != nil {
			return err
		}
		if _, err := uc.customs.Delete(ctx, key); err != nil {
			return err
		}
		event, err := events.NewCustomStrategyDeleted(settings.SystemTenant, customPayload(c), origin, uc.clock.Now())
		if err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
}
