package strategy

import (
	"context"
	"maps"
	"slices"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// ConfigureStrategyInput is what an admin chooses for a strategy.
type ConfigureStrategyInput struct {
	Structure  strategy.Structure
	Enabled    bool
	Parameters map[string]float64
	Origin     events.Origin
}

// ConfigureStrategy turns a strategy on or off and tunes its parameters.
type ConfigureStrategy struct {
	transactor application.Transactor
	configs    strategy.Configs
	recorder   events.Recorder
	clock      application.Clock
}

// NewConfigureStrategy wires the use case.
func NewConfigureStrategy(transactor application.Transactor, configs strategy.Configs, recorder events.Recorder,
	clock application.Clock) *ConfigureStrategy {
	return &ConfigureStrategy{transactor, configs, recorder, clock}
}

// Execute returns strategy.ErrUnknownStrategy or strategy.ErrInvalidConfig for
// a bad request.
func (uc *ConfigureStrategy) Execute(ctx context.Context, input ConfigureStrategyInput) (CatalogEntry, error) {
	d, err := strategy.Describe(input.Structure)
	if err != nil {
		return CatalogEntry{}, err
	}
	config := strategy.Config{Structure: input.Structure, Enabled: input.Enabled, Parameters: maps.Clone(input.Parameters)}
	if err := d.Check(config); err != nil {
		return CatalogEntry{}, err
	}
	event, err := events.NewStrategyConfigChanged(settings.SystemTenant, events.StrategyConfigPayload{Structure: string(config.Structure),
		Enabled: config.Enabled, Parameters: slices.Sorted(maps.Keys(config.Parameters))}, input.Origin, uc.clock.Now())
	if err != nil {
		return CatalogEntry{}, err
	}
	err = uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		if err := uc.configs.Save(ctx, config); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
	if err != nil {
		return CatalogEntry{}, err
	}
	return CatalogEntry{Descriptor: d, Config: config, Configured: true}, nil
}
