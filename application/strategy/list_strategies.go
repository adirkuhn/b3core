package strategy

import (
	"context"
	"fmt"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// CatalogEntry is a strategy of the engine with what an admin chose for it.
type CatalogEntry struct {
	strategy.Descriptor
	// Config is the configuration in force: on, with the defaults, until an
	// admin chooses otherwise.
	Config strategy.Config
	// Configured tells a strategy an admin changed.
	Configured bool
}

// ListStrategies reads the catalog of the strategies.
type ListStrategies struct {
	transactor application.Transactor
	configs    strategy.Configs
}

// NewListStrategies wires the use case.
func NewListStrategies(transactor application.Transactor, configs strategy.Configs) *ListStrategies {
	return &ListStrategies{transactor, configs}
}

// List returns every strategy of the catalog, in its order.
func (uc *ListStrategies) List(ctx context.Context) ([]CatalogEntry, error) {
	configs, err := uc.read(ctx)
	if err != nil {
		return nil, err
	}
	catalog := strategy.Catalog()
	out := make([]CatalogEntry, len(catalog))
	for i, d := range catalog {
		out[i] = entryOf(d, configs)
	}
	return out, nil
}

// Get returns one strategy, or strategy.ErrUnknownStrategy.
func (uc *ListStrategies) Get(ctx context.Context, s strategy.Structure) (CatalogEntry, error) {
	d, err := strategy.Describe(s)
	if err != nil {
		return CatalogEntry{}, err
	}
	configs, err := uc.read(ctx)
	if err != nil {
		return CatalogEntry{}, err
	}
	return entryOf(d, configs), nil
}

func (uc *ListStrategies) read(ctx context.Context) (map[strategy.Structure]strategy.Config, error) {
	var configs map[strategy.Structure]strategy.Config
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		configs, err = uc.configs.All(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read strategy configs: %w", err)
	}
	return valid(configs), nil
}

func entryOf(d strategy.Descriptor, configs map[strategy.Structure]strategy.Config) CatalogEntry {
	c, ok := configs[d.Structure]
	if !ok {
		c = strategy.Config{Structure: d.Structure, Enabled: true}
	}
	return CatalogEntry{Descriptor: d, Config: c, Configured: ok}
}
