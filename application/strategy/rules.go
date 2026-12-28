package strategy

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// RuleSource reads what the engine is told: the platform settings and what an
// admin chose for each strategy. Without Strategies every strategy is on,
// with its defaults.
type RuleSource struct {
	Settings   settings.Repository
	Strategies strategy.Configs
	// Customs are the strategies admins built; without it there are none.
	Customs strategy.CustomStrategies
}

// Rules reads the rules of the engine. A configuration that no longer fits
// its strategy, after an upgrade, is ignored.
func (r RuleSource) Rules(ctx context.Context, transactor application.Transactor) (strategy.Rules, error) {
	var rules strategy.Rules
	err := transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		_, rules, err = r.read(ctx)
		return err
	})
	return rules, err
}

// read reads the settings and the rules in the transaction of the context.
func (r RuleSource) read(ctx context.Context) (settings.Values, strategy.Rules, error) {
	var values map[string]string
	var configs map[strategy.Structure]strategy.Config
	var err error
	if r.Settings != nil {
		if values, err = r.Settings.All(ctx); err != nil {
			return nil, strategy.Rules{}, err
		}
	}
	if r.Strategies != nil {
		if configs, err = r.Strategies.All(ctx); err != nil {
			return nil, strategy.Rules{}, err
		}
	}
	rules := settings.Values(values).Rules()
	rules.Strategies = valid(configs)
	if r.Customs != nil {
		customs, err := r.Customs.List(ctx)
		if err != nil {
			return nil, strategy.Rules{}, err
		}
		rules.Customs = usable(customs)
	}
	return values, rules, nil
}

// usable keeps the strategies admins built that are on and still pass the
// checks of their template.
func usable(customs []strategy.CustomStrategy) []strategy.CustomStrategy {
	var out []strategy.CustomStrategy
	for _, c := range customs {
		if c.Enabled && c.Check() == nil {
			out = append(out, c)
		}
	}
	return out
}

// valid keeps the configurations of strategies of the catalog that pass its
// checks.
func valid(configs map[strategy.Structure]strategy.Config) map[strategy.Structure]strategy.Config {
	out := make(map[strategy.Structure]strategy.Config, len(configs))
	for s, c := range configs {
		if d, err := strategy.Describe(s); err == nil && d.Check(c) == nil {
			out[s] = c
		}
	}
	return out
}
