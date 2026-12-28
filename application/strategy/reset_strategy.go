package strategy

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// ResetStrategyInput names the strategy.
type ResetStrategyInput struct {
	Structure strategy.Structure
	Origin    events.Origin
}

// ResetStrategy brings a strategy back to its defaults: on, with the
// parameters of the engine.
type ResetStrategy struct {
	transactor application.Transactor
	configs    strategy.Configs
	recorder   events.Recorder
	clock      application.Clock
}

// NewResetStrategy wires the use case.
func NewResetStrategy(transactor application.Transactor, configs strategy.Configs, recorder events.Recorder,
	clock application.Clock) *ResetStrategy {
	return &ResetStrategy{transactor, configs, recorder, clock}
}

// Execute returns strategy.ErrUnknownStrategy for a strategy not in the
// catalog. A strategy already at its defaults is left as it is.
func (uc *ResetStrategy) Execute(ctx context.Context, input ResetStrategyInput) error {
	if _, err := strategy.Describe(input.Structure); err != nil {
		return err
	}
	event, err := events.NewStrategyConfigReset(settings.SystemTenant, events.StrategyConfigPayload{Structure: string(input.Structure),
		Enabled: true}, input.Origin, uc.clock.Now())
	if err != nil {
		return err
	}
	return uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		removed, err := uc.configs.Remove(ctx, input.Structure)
		if err != nil || !removed {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
}
