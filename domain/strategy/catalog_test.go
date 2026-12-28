package strategy_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
)

func TestTheCatalogDescribesEveryStrategyOfTheEngine(t *testing.T) {
	catalog := strategy.Catalog()
	seen := map[strategy.Structure]bool{}
	for _, d := range catalog {
		if seen[d.Structure] {
			t.Errorf("%s twice", d.Structure)
		}
		seen[d.Structure] = true
		if d.Family == "" {
			t.Errorf("%s has no family", d.Structure)
		}
		if d.UnlimitedLoss != strategy.SellsAlone(d.Structure) {
			t.Errorf("%s: unlimited loss = %v", d.Structure, d.UnlimitedLoss)
		}
		for _, p := range d.Parameters {
			if p.Key == "" || p.Default < p.Min || p.Default > p.Max || p.Min >= p.Max {
				t.Errorf("%s: parameter %+v", d.Structure, p)
			}
		}
	}
	// Every structure the engine suggests is in the catalog; a strategy
	// built by hand is not one of them.
	for _, regime := range []chart.Regime{chart.Uptrend, chart.BullishReversal, chart.Downtrend, chart.BearishReversal, chart.Range} {
		for _, rank := range []float64{0.1, 0.4, 0.9} {
			for _, idea := range strategy.Suggest(situation(regime, rank)) {
				if !seen[idea.Structure] {
					t.Errorf("%s is not in the catalog", idea.Structure)
				}
			}
		}
	}
	if seen[strategy.Custom] {
		t.Error("the catalog lists the strategy built by hand")
	}
	if len(catalog) < 48 {
		t.Errorf("%d strategies", len(catalog))
	}
	if _, err := strategy.Describe("nothing"); !errors.Is(err, strategy.ErrUnknownStrategy) {
		t.Errorf("unknown strategy: %v", err)
	}
}

func TestAStrategyTurnedOffGivesNoIdea(t *testing.T) {
	s := situation(chart.Range, 0.9)
	before := structures(strategy.Suggest(s))
	if !slices.Contains(before, strategy.ShortStrangle) || !slices.Contains(before, strategy.IronCondor) {
		t.Fatalf("before = %v", before)
	}
	s.Rules.Strategies = map[strategy.Structure]strategy.Config{
		strategy.ShortStrangle: {Structure: strategy.ShortStrangle, Enabled: false},
		strategy.IronCondor:    {Structure: strategy.IronCondor, Enabled: true},
	}
	after := structures(strategy.Suggest(s))
	if slices.Contains(after, strategy.ShortStrangle) || !slices.Contains(after, strategy.IronCondor) || len(after) != len(before)-1 {
		t.Errorf("after = %v", after)
	}
}

func TestAConfigIsCheckedAgainstItsStrategy(t *testing.T) {
	d, err := strategy.Describe(strategy.IronCondor)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Check(strategy.Config{Structure: strategy.IronCondor, Enabled: true}); err != nil {
		t.Errorf("plain config: %v", err)
	}
	err = d.Check(strategy.Config{Structure: strategy.IronCondor, Parameters: map[string]float64{"nothing": 1}})
	var invalid *strategy.InvalidConfigError
	if !errors.Is(err, strategy.ErrInvalidConfig) || !errors.As(err, &invalid) || invalid.Parameter != "nothing" {
		t.Errorf("unknown parameter: %v", err)
	}
	if err := d.Check(strategy.Config{Structure: strategy.ShortStrangle}); !errors.Is(err, strategy.ErrInvalidConfig) {
		t.Errorf("config of another strategy: %v", err)
	}
}
