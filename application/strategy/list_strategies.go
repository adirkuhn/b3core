package strategy

import (
	"context"
	"errors"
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
	// Custom is the strategy an admin built, nil for one of the engine.
	Custom *strategy.CustomStrategy
}

// ListStrategies reads the catalog of the strategies.
type ListStrategies struct {
	transactor application.Transactor
	configs    strategy.Configs
	customs    strategy.CustomStrategies
}

// NewListStrategies wires the use case.
func NewListStrategies(transactor application.Transactor, configs strategy.Configs, customs strategy.CustomStrategies) *ListStrategies {
	return &ListStrategies{transactor, configs, customs}
}

// List returns every strategy of the catalog, in its order, then those
// admins built, oldest first.
func (uc *ListStrategies) List(ctx context.Context) ([]CatalogEntry, error) {
	configs, customs, err := uc.read(ctx)
	if err != nil {
		return nil, err
	}
	catalog := strategy.Catalog()
	out := make([]CatalogEntry, 0, len(catalog)+len(customs))
	for _, d := range catalog {
		out = append(out, entryOf(d, configs))
	}
	for _, c := range customs {
		out = append(out, builtOf(c))
	}
	return out, nil
}

// Get returns one strategy, or strategy.ErrUnknownStrategy.
func (uc *ListStrategies) Get(ctx context.Context, s strategy.Structure) (CatalogEntry, error) {
	if strategy.IsCustom(s) {
		var c strategy.CustomStrategy
		err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
			c, err = uc.customs.Get(ctx, s)
			return err
		})
		if errors.Is(err, strategy.ErrCustomNotFound) {
			return CatalogEntry{}, fmt.Errorf("%w: %s", strategy.ErrUnknownStrategy, s)
		}
		if err != nil {
			return CatalogEntry{}, err
		}
		return builtOf(c), nil
	}
	d, err := strategy.Describe(s)
	if err != nil {
		return CatalogEntry{}, err
	}
	configs, _, err := uc.read(ctx)
	if err != nil {
		return CatalogEntry{}, err
	}
	return entryOf(d, configs), nil
}

func (uc *ListStrategies) read(ctx context.Context) (map[strategy.Structure]strategy.Config, []strategy.CustomStrategy, error) {
	var configs map[strategy.Structure]strategy.Config
	var customs []strategy.CustomStrategy
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		if configs, err = uc.configs.All(ctx); err != nil {
			return err
		}
		customs, err = uc.customs.List(ctx)
		return err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("read strategy configs: %w", err)
	}
	return valid(configs), customs, nil
}

func builtOf(c strategy.CustomStrategy) CatalogEntry {
	return CatalogEntry{Descriptor: strategy.Descriptor{Structure: c.Key, Family: strategy.Built},
		Config: strategy.Config{Structure: c.Key, Enabled: c.Enabled}, Configured: true, Custom: &c}
}

func entryOf(d strategy.Descriptor, configs map[strategy.Structure]strategy.Config) CatalogEntry {
	c, ok := configs[d.Structure]
	if !ok {
		c = strategy.Config{Structure: d.Structure, Enabled: true}
	}
	return CatalogEntry{Descriptor: d, Config: c, Configured: ok}
}
