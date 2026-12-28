package strategy_test

import (
	"errors"
	"math"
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

func TestEveryStrategyTunesItsExpiries(t *testing.T) {
	for _, d := range strategy.Catalog() {
		keys := map[string]bool{}
		for _, p := range d.Parameters {
			keys[p.Key] = true
		}
		for _, key := range []string{"nearest_sessions", "typical_sessions", "farthest_sessions"} {
			if !keys[key] {
				t.Errorf("%s has no %s", d.Structure, key)
			}
		}
	}
}

func TestParametersOutOfOrderAreRefused(t *testing.T) {
	for _, tt := range []struct {
		structure strategy.Structure
		values    map[string]float64
		field     string
	}{
		{strategy.IronCondor, map[string]float64{"nearest_sessions": 30}, "typical_sessions"},
		{strategy.IronCondor, map[string]float64{"typical_sessions": 50}, "farthest_sessions"},
		{strategy.BullPutSpread, map[string]float64{"lowest_delta": 0.5, "highest_delta": 0.4}, "highest_delta"},
		{strategy.BullCallSpread, map[string]float64{"partial_at": 3}, "take_profit"},
		{strategy.THL, map[string]float64{"long_nearest_sessions": 120}, "long_typical_sessions"},
		{strategy.ShortStrangle, map[string]float64{"sold_delta": 0.9}, "sold_delta"},
		{strategy.LongStrangle, map[string]float64{"use_typical_move": 0.5}, "use_typical_move"},
	} {
		d, _ := strategy.Describe(tt.structure)
		err := d.Check(strategy.Config{Structure: tt.structure, Parameters: tt.values})
		var invalid *strategy.InvalidConfigError
		if !errors.As(err, &invalid) || invalid.Parameter != tt.field {
			t.Errorf("%s %v: %v, want %s", tt.structure, tt.values, err, tt.field)
		}
	}
	d, _ := strategy.Describe(strategy.IronCondor)
	if err := d.Check(strategy.Config{Structure: strategy.IronCondor, Parameters: map[string]float64{"nearest_sessions": 15,
		"typical_sessions": 25, "farthest_sessions": 40, "lowest_delta": 0.12, "highest_delta": 0.25}}); err != nil {
		t.Errorf("a valid tuning: %v", err)
	}
}

func ideaOf(t *testing.T, s strategy.Situation, structure strategy.Structure) strategy.Idea {
	t.Helper()
	for _, idea := range strategy.Suggest(s) {
		if idea.Structure == structure {
			return idea
		}
	}
	t.Fatalf("no %s among %v", structure, structures(strategy.Suggest(s)))
	return strategy.Idea{}
}

func tuned(s strategy.Situation, structure strategy.Structure, values map[string]float64) strategy.Situation {
	s.Rules.Strategies = map[strategy.Structure]strategy.Config{structure: {Structure: structure, Enabled: true, Parameters: values}}
	return s
}

func TestATunedDeltaMovesTheStrikesSold(t *testing.T) {
	s := situation(chart.Range, 0.9)
	plain := ideaOf(t, s, strategy.ShortStrangle)
	closer := ideaOf(t, tuned(s, strategy.ShortStrangle, map[string]float64{"sold_delta": 0.35}), strategy.ShortStrangle)
	strikes := func(i strategy.Idea) (call, put float64) {
		for _, l := range i.Legs {
			if l.Instrument == strategy.Call {
				call = l.Strike
			} else {
				put = l.Strike
			}
		}
		return call, put
	}
	call, put := strikes(plain)
	nearCall, nearPut := strikes(closer)
	if !(nearCall < call && nearPut > put) {
		t.Errorf("delta 0.35 sells %v/%v, delta 0.20 sells %v/%v: want both nearer the money", nearCall, nearPut, call, put)
	}
}

func TestATunedWindowMovesTheExpiry(t *testing.T) {
	s := situation(chart.Range, 0.9)
	plain := ideaOf(t, s, strategy.IronCondor)
	later := ideaOf(t, tuned(s, strategy.IronCondor, map[string]float64{"nearest_sessions": 30, "typical_sessions": 40,
		"farthest_sessions": 60}), strategy.IronCondor)
	if !later.Expiry.After(plain.Expiry) {
		t.Errorf("expiry %s, the default one %s", later.Expiry, plain.Expiry)
	}
	// The other strategies keep their window.
	if got := ideaOf(t, tuned(s, strategy.IronCondor, map[string]float64{"nearest_sessions": 30, "typical_sessions": 40,
		"farthest_sessions": 60}), strategy.CoveredCall); !got.Expiry.Equal(ideaOf(t, s, strategy.CoveredCall).Expiry) {
		t.Errorf("covered call moved to %s", got.Expiry)
	}
}

func TestATunedPlanTakesItsProfitElsewhere(t *testing.T) {
	s := situation(chart.Uptrend, 0.1)
	plain := ideaOf(t, s, strategy.BullCallSpread)
	more := ideaOf(t, tuned(s, strategy.BullCallSpread, map[string]float64{"take_profit": 3, "exit_sessions": 8}), strategy.BullCallSpread)
	cost := more.Legs.Cost()
	if math.Abs(*more.Plan.TakeProfit-3*cost) > 1e-9 || math.Abs(*plain.Plan.TakeProfit-2*plain.Legs.Cost()) > 1e-9 {
		t.Errorf("take profit %v for a cost of %v; the default %v", *more.Plan.TakeProfit, cost, *plain.Plan.TakeProfit)
	}
	if !more.Plan.ExitBy.Before(plain.Plan.ExitBy) {
		t.Errorf("exit by %s, the default %s", more.Plan.ExitBy, plain.Plan.ExitBy)
	}
}
