package strategy_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
)

func putRatio() strategy.CustomStrategy {
	id := uuid.New()
	return strategy.CustomStrategy{ID: id, Key: strategy.NewCustomKey(id), Name: "Put ratio 1x2", Enabled: true,
		Template: strategy.Template{
			Legs: []strategy.LegTemplate{
				{Side: strategy.Buy, Instrument: strategy.Put, Ratio: 1, Strike: strategy.ByDelta, Value: 0.40},
				{Side: strategy.Sell, Instrument: strategy.Put, Ratio: 2, Strike: strategy.FromLeg, From: 0, Value: -0.05},
			},
			Expiry: strategy.Window{Nearest: 10, Typical: 21, Farthest: 45}, TakeProfit: 0.5, StopLoss: 0.5, ExitSessions: 3,
		}}
}

func withCustom(s strategy.Situation, c strategy.CustomStrategy) strategy.Situation {
	s.Rules.Customs = []strategy.CustomStrategy{c}
	return s
}

func TestAStrategyAnAdminBuiltIsSuggestedLikeTheOthers(t *testing.T) {
	c := putRatio()
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	s := withCustom(situation(chart.Range, 0.9), c)
	idea := ideaOf(t, s, c.Key)
	if len(idea.Legs) != 2 || idea.Legs[0].Quantity != 1 || idea.Legs[1].Quantity != 2 || idea.Legs[1].Side != strategy.Sell ||
		!(idea.Legs[1].Strike < idea.Legs[0].Strike) {
		t.Fatalf("legs = %+v", idea.Legs)
	}
	if idea.Plan == nil || idea.Plan.ExitBy.IsZero() || !idea.Plan.ExitBy.Before(idea.Expiry) || idea.ProbTheoretical <= 0 {
		t.Errorf("plan = %+v, idea = %+v", idea.Plan, idea)
	}
	if profit, limited := idea.Legs.MaxProfit(); limited && (idea.Plan.ProfitTarget == nil || *idea.Plan.ProfitTarget != 0.5*profit) {
		t.Errorf("profit target = %v of %v", idea.Plan.ProfitTarget, profit)
	}
	// Off, or out of its regime, it is not suggested.
	c.Enabled = false
	if slices := structures(strategy.Suggest(withCustom(situation(chart.Range, 0.9), c))); contains(slices, c.Key) {
		t.Error("a custom strategy turned off was suggested")
	}
	c.Enabled, c.Template.Regimes = true, []chart.Regime{chart.Uptrend}
	if contains(structures(strategy.Suggest(withCustom(situation(chart.Range, 0.9), c))), c.Key) {
		t.Error("a custom strategy was suggested out of its regime")
	}
}

func TestACustomStrategyWithoutALimitEarnsOnItsMargin(t *testing.T) {
	id := uuid.New()
	c := strategy.CustomStrategy{ID: id, Key: strategy.NewCustomKey(id), Name: "Naked call", Enabled: true, Template: strategy.Template{
		Legs:   []strategy.LegTemplate{{Side: strategy.Sell, Instrument: strategy.Call, Ratio: 1, Strike: strategy.ByDelta, Value: 0.2}},
		Expiry: strategy.Window{Nearest: 10, Typical: 21, Farthest: 45}}}
	idea := ideaOf(t, withCustom(situation(chart.Range, 0.9), c), c.Key)
	if idea.Plan.Margin == nil || idea.Returns == nil {
		t.Errorf("plan = %+v, returns = %+v", idea.Plan, idea.Returns)
	}
}

func TestACustomStrategyTakesItsLaterLegsLater(t *testing.T) {
	id := uuid.New()
	c := strategy.CustomStrategy{ID: id, Key: strategy.NewCustomKey(id), Name: "Calendar", Enabled: true, Template: strategy.Template{
		Legs: []strategy.LegTemplate{
			{Side: strategy.Sell, Instrument: strategy.Call, Ratio: 1, Strike: strategy.AtTheMoney},
			{Side: strategy.Buy, Instrument: strategy.Call, Ratio: 1, Strike: strategy.FromLeg, From: 0, Later: true},
		},
		Expiry: strategy.Window{Nearest: 10, Typical: 21, Farthest: 45}, LaterExpiry: strategy.Window{Nearest: 10, Typical: 21, Farthest: 130}}}
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	ideas := strategy.Suggest(withCustom(situation(chart.Range, 0.9), c))
	for _, idea := range ideas {
		if idea.Structure == c.Key {
			if idea.Legs[1].Later == nil || !idea.Legs[1].Later.Expiry.After(idea.Expiry) || idea.Legs[1].Strike != idea.Legs[0].Strike {
				t.Errorf("legs = %+v", idea.Legs)
			}
			return
		}
	}
	_, rejected := strategy.Consider(withCustom(situation(chart.Range, 0.9), c))
	t.Fatalf("no calendar; rejected %+v", rejected)
}

func TestACustomStrategyIsChecked(t *testing.T) {
	for field, change := range map[string]func(*strategy.CustomStrategy){
		"key":           func(c *strategy.CustomStrategy) { c.Key = strategy.ShortStrangle },
		"name":          func(c *strategy.CustomStrategy) { c.Name = "ab" },
		"name ":         func(c *strategy.CustomStrategy) { c.Name = "Trava \u202eadla" },
		"description ":  func(c *strategy.CustomStrategy) { c.Description = "Compra\u200b call" },
		"description":   func(c *strategy.CustomStrategy) { c.Description = "a\x00b" },
		"legs":          func(c *strategy.CustomStrategy) { c.Template.Legs = nil },
		"legs.1.ratio":  func(c *strategy.CustomStrategy) { c.Template.Legs[1].Ratio = 11 },
		"legs.0.value":  func(c *strategy.CustomStrategy) { c.Template.Legs[0].Value = 1.2 },
		"legs.1.from":   func(c *strategy.CustomStrategy) { c.Template.Legs[1].From = 1 },
		"legs.0.side":   func(c *strategy.CustomStrategy) { c.Template.Legs[0].Side = "hold" },
		"legs.0.strike": func(c *strategy.CustomStrategy) { c.Template.Legs[0].Strike = "magic" },
		"regimes":       func(c *strategy.CustomStrategy) { c.Template.Regimes = []chart.Regime{"sideways"} },
		"brackets":      func(c *strategy.CustomStrategy) { c.Template.Brackets = []strategy.Bracket{strategy.Unknown} },
		"expiry": func(c *strategy.CustomStrategy) {
			c.Template.Expiry = strategy.Window{Nearest: 30, Typical: 20, Farthest: 40}
		},
		"later_expiry":  func(c *strategy.CustomStrategy) { c.Template.Legs[1].Later = true },
		"take_profit":   func(c *strategy.CustomStrategy) { c.Template.TakeProfit = 1.5 },
		"exit_sessions": func(c *strategy.CustomStrategy) { c.Template.ExitSessions = 45 },
		"direction":     func(c *strategy.CustomStrategy) { c.Template.Direction = "up" },
		"legs.0.ratio":  func(c *strategy.CustomStrategy) { c.Template.Legs[0].Ratio = 0 },
		"legs.0.strike ": func(c *strategy.CustomStrategy) {
			c.Template.Legs[0] = strategy.LegTemplate{Side: strategy.Buy, Instrument: strategy.Stock, Ratio: 1, Strike: strategy.AtTheMoney}
		},
	} {
		c := putRatio()
		change(&c)
		var invalid *strategy.InvalidCustomError
		if err := c.Check(); !errors.As(err, &invalid) || invalid.Field != trim(field) {
			t.Errorf("%s: %v", field, err)
		}
	}
	if strategy.IsCustom(strategy.ShortStrangle) || !strategy.IsCustom(strategy.NewCustomKey(uuid.New())) {
		t.Error("custom keys")
	}
}

func contains(list []strategy.Structure, s strategy.Structure) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func trim(s string) string {
	for len(s) > 0 && s[len(s)-1] == ' ' {
		s = s[:len(s)-1]
	}
	return s
}
