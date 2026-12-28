package strategy_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// configs keeps the configuration of the strategies in memory.
type configs struct {
	saved map[strategy.Structure]strategy.Config
	err   error
}

func (c *configs) All(ctx context.Context) (map[strategy.Structure]strategy.Config, error) {
	if ctx.Value(inTenant{}) == nil {
		return nil, errors.New("configs are read in a transaction")
	}
	out := map[strategy.Structure]strategy.Config{}
	for k, v := range c.saved {
		out[k] = v
	}
	return out, c.err
}

func (c *configs) Save(ctx context.Context, config strategy.Config) error {
	if ctx.Value(inTenant{}) == nil {
		return errors.New("configs are saved in a transaction")
	}
	if c.saved == nil {
		c.saved = map[strategy.Structure]strategy.Config{}
	}
	c.saved[config.Structure] = config
	return c.err
}

func (c *configs) Remove(ctx context.Context, s strategy.Structure) (bool, error) {
	_, ok := c.saved[s]
	delete(c.saved, s)
	return ok, c.err
}

var admin = events.Origin{ActorURI: "urn:b3lab:user:admin", CorrelationID: uuid.New()}

func TestTheCatalogListsEveryStrategyWithItsConfig(t *testing.T) {
	stored := &configs{saved: map[strategy.Structure]strategy.Config{
		strategy.ShortStrangle: {Structure: strategy.ShortStrangle, Enabled: false},
		// A strategy the engine no longer has is left out.
		"gone": {Structure: "gone", Enabled: true},
	}}
	tx := &transactor{}
	uc := appstrategy.NewListStrategies(tx, stored, &customs{})
	all, err := uc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(strategy.Catalog()) {
		t.Fatalf("%d strategies, want %d", len(all), len(strategy.Catalog()))
	}
	for _, s := range all {
		switch s.Structure {
		case strategy.ShortStrangle:
			if s.Config.Enabled || !s.Configured {
				t.Errorf("short strangle = %+v", s)
			}
		default:
			if !s.Config.Enabled || s.Configured {
				t.Errorf("%s = %+v", s.Structure, s)
			}
		}
	}
	one, err := uc.Get(context.Background(), strategy.ShortStrangle)
	if err != nil || one.Config.Enabled || one.Family != strategy.Volatility {
		t.Errorf("get = %+v, %v", one, err)
	}
	if _, err := uc.Get(context.Background(), "gone"); !errors.Is(err, strategy.ErrUnknownStrategy) {
		t.Errorf("unknown = %v", err)
	}
	for _, tenant := range tx.tenants {
		if tenant != settings.SystemTenant {
			t.Errorf("read in tenant %s", tenant)
		}
	}
}

func TestAnAdminTurnsAStrategyOffAndBack(t *testing.T) {
	stored, recorded := &configs{}, &recorder{}
	tx := &transactor{}
	configure := appstrategy.NewConfigureStrategy(tx, stored, recorded, clock{})
	got, err := configure.Execute(context.Background(), appstrategy.ConfigureStrategyInput{Structure: strategy.IronCondor, Enabled: false, Origin: admin})
	if err != nil || got.Config.Enabled || !got.Configured {
		t.Fatalf("configure = %+v, %v", got, err)
	}
	if c := stored.saved[strategy.IronCondor]; c.Enabled {
		t.Errorf("stored %+v", c)
	}
	if len(recorded.events) != 1 || recorded.events[0].Type != "strategy.config.changed" ||
		recorded.events[0].EntityURI != "urn:b3lab:strategy:iron_condor" || recorded.events[0].TenantID != settings.SystemTenant {
		t.Fatalf("events = %+v", recorded.events)
	}
	// Unknown strategies and parameters are refused, and nothing is stored.
	for _, in := range []appstrategy.ConfigureStrategyInput{
		{Structure: "nothing", Enabled: true},
		{Structure: strategy.Box, Enabled: true, Parameters: map[string]float64{"nothing": 1}},
	} {
		in.Origin = admin
		if _, err := configure.Execute(context.Background(), in); err == nil {
			t.Errorf("%+v was accepted", in)
		}
	}
	if len(stored.saved) != 1 || len(recorded.events) != 1 {
		t.Errorf("a refused config was stored: %v, %d events", stored.saved, len(recorded.events))
	}
	reset := appstrategy.NewResetStrategy(tx, stored, recorded, clock{})
	if err := reset.Execute(context.Background(), appstrategy.ResetStrategyInput{Structure: strategy.IronCondor, Origin: admin}); err != nil {
		t.Fatal(err)
	}
	if len(stored.saved) != 0 || len(recorded.events) != 2 || recorded.events[1].Type != "strategy.config.reset" {
		t.Errorf("after reset: %v, %+v", stored.saved, recorded.events)
	}
	// Resetting a strategy at its defaults records nothing.
	if err := reset.Execute(context.Background(), appstrategy.ResetStrategyInput{Structure: strategy.IronCondor, Origin: admin}); err != nil || len(recorded.events) != 2 {
		t.Errorf("reset again: %v, %d events", err, len(recorded.events))
	}
	if err := reset.Execute(context.Background(), appstrategy.ResetStrategyInput{Structure: "nothing", Origin: admin}); !errors.Is(err, strategy.ErrUnknownStrategy) {
		t.Errorf("reset unknown: %v", err)
	}
}

func TestTheEngineFollowsTheConfigOfTheStrategies(t *testing.T) {
	stored := &configs{saved: map[strategy.Structure]strategy.Config{
		strategy.ShortStrangle: {Structure: strategy.ShortStrangle, Enabled: false},
		// A config that no longer fits its strategy is ignored, not trusted.
		strategy.Box: {Structure: strategy.Box, Enabled: false, Parameters: map[string]float64{"nothing": 1}},
	}}
	rules, err := appstrategy.RuleSource{Settings: settingsStub{}, Strategies: stored}.Rules(context.Background(), &transactor{})
	if err != nil {
		t.Fatal(err)
	}
	if rules.On(strategy.ShortStrangle) || !rules.On(strategy.Box) || !rules.On(strategy.IronCondor) {
		t.Errorf("rules = %+v", rules.Strategies)
	}
}
