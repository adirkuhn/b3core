package strategy

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// ChangeCustomStrategy rewrites a strategy an admin built. Ideas already
// saved keep their legs; new ones follow the new template.
type ChangeCustomStrategy struct {
	transactor application.Transactor
	customs    strategy.CustomStrategies
	recorder   events.Recorder
	clock      application.Clock
}

// NewChangeCustomStrategy wires the use case.
func NewChangeCustomStrategy(transactor application.Transactor, customs strategy.CustomStrategies, recorder events.Recorder,
	clock application.Clock) *ChangeCustomStrategy {
	return &ChangeCustomStrategy{transactor, customs, recorder, clock}
}

// Execute returns strategy.ErrBuiltIn for a strategy of the engine,
// strategy.ErrCustomNotFound, or strategy.ErrInvalidCustom.
func (uc *ChangeCustomStrategy) Execute(ctx context.Context, key strategy.Structure, input CustomStrategyInput) (strategy.CustomStrategy, error) {
	if err := custom(key); err != nil {
		return strategy.CustomStrategy{}, err
	}
	now := uc.clock.Now()
	var changed strategy.CustomStrategy
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		c, err := uc.customs.Get(ctx, key)
		if err != nil {
			return err
		}
		changed = input.apply(c)
		changed.UpdatedAt = now
		if err := changed.Check(); err != nil {
			return err
		}
		event, err := events.NewCustomStrategyChanged(settings.SystemTenant, customPayload(changed), input.Origin, now)
		if err != nil {
			return err
		}
		if err := uc.customs.Save(ctx, changed); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
	if err != nil {
		return strategy.CustomStrategy{}, err
	}
	return changed, nil
}

// custom tells a key that is not one of a strategy admins built.
func custom(key strategy.Structure) error {
	if strategy.IsCustom(key) {
		return nil
	}
	if _, err := strategy.Describe(key); err == nil {
		return strategy.ErrBuiltIn
	}
	return strategy.ErrCustomNotFound
}
