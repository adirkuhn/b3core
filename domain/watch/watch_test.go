package watch_test

import (
	"errors"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
)

var (
	monday  = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	tuesday = time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
)

func TestAnItemIsChecked(t *testing.T) {
	got, err := watch.NewItem("PETR4", new(36.0), new(40.0))
	if err != nil || got.Ticker != "PETR4" || *got.BuyBelow != 36 {
		t.Errorf("NewItem() = %+v, %v", got, err)
	}
	if _, err := watch.NewItem("VALE3", nil, nil); err != nil {
		t.Errorf("an item without levels: %v", err)
	}
	for name, tc := range map[string]struct {
		ticker    string
		buy, sell *float64
	}{
		"bad ticker":    {"petr4", nil, nil},
		"option":        {"PETRA330", nil, nil},
		"zero":          {"PETR4", new(0.0), nil},
		"negative":      {"PETR4", nil, new(-1.0)},
		"crossed":       {"PETR4", new(40.0), new(36.0)},
		"same":          {"PETR4", new(36.0), new(36.0)},
		"far too large": {"PETR4", new(2e6), nil},
	} {
		if _, err := watch.NewItem(tc.ticker, tc.buy, tc.sell); !errors.Is(err, watch.ErrInvalid) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func TestAnEntryIsChecked(t *testing.T) {
	if got, err := watch.NewEntry(strategy.Structure("fence"), -0.3); err != nil || got.Target != -0.3 {
		t.Errorf("NewEntry() = %+v, %v", got, err)
	}
	for name, s := range map[string]strategy.Structure{"custom": strategy.Custom, "empty": "", "odd": "Fence!"} {
		if _, err := watch.NewEntry(s, 1); !errors.Is(err, watch.ErrInvalid) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	if _, err := watch.NewEntry("fence", 1e7); !errors.Is(err, watch.ErrInvalid) {
		t.Errorf("a huge target: %v", err)
	}
}

func idea(structure strategy.Structure, cost float64) watch.Idea {
	return watch.Idea{Structure: structure, Cost: cost, Expiry: time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)}
}

func kinds(notes []alerts.Notification) []alerts.Kind {
	out := make([]alerts.Kind, len(notes))
	for i, n := range notes {
		out[i] = n.Kind
	}
	return out
}

func TestALevelIsToldWhenTheSessionReachesIt(t *testing.T) {
	item := watch.Item{Ticker: "PETR4", BuyBelow: new(36.0), SellAbove: new(40.0), UpdatedAt: monday.Add(-24 * time.Hour)}
	session := watch.Session{Date: tuesday, Bar: &chart.Bar{Date: tuesday, Low: 35.8, High: 37, Close: 36.5},
		Before: &chart.Bar{Date: monday, Low: 36.4, High: 37.2, Close: 36.9}}
	got := watch.Check(item, alerts.DefaultRule, session)
	if len(got) != 1 || got[0].Kind != alerts.LevelReached || got[0].Mark != alerts.BuyBelow || *got[0].Price != 35.8 ||
		*got[0].Level != 36 || !got[0].Date.Equal(tuesday) || got[0].Ticker != "PETR4" {
		t.Fatalf("Check() = %+v", got)
	}
	// Staying beyond the level tells nothing more.
	session.Before.Low = 35.9
	if got := watch.Check(item, alerts.DefaultRule, session); len(got) != 0 {
		t.Errorf("a level reached the session before: %+v", got)
	}
	// Unless the user set it after that session.
	item.UpdatedAt = monday.Add(30 * time.Hour)
	if got := watch.Check(item, alerts.DefaultRule, session); len(got) != 1 {
		t.Errorf("a level set after the session before: %+v", got)
	}
	session.Bar.High, session.Before.High = 40.1, 39
	if got := watch.Check(item, alerts.DefaultRule, session); len(got) != 2 || got[1].Mark != alerts.SellAbove || *got[1].Price != 40.1 {
		t.Errorf("both levels: %+v", got)
	}
	if got := watch.Check(item, alerts.Rule{RuleInput: alerts.RuleInput{WatchIdeas: true}}, session); len(got) != 0 {
		t.Errorf("a rule without levels: %+v", got)
	}
	if got := watch.Check(item, alerts.DefaultRule, watch.Session{Date: tuesday}); len(got) != 0 {
		t.Errorf("a session without a bar: %+v", got)
	}
}

func TestEverySetupOfAWatchedShareIsTold(t *testing.T) {
	level := 30.0
	session := watch.Session{Date: tuesday, Signals: []chart.Signal{
		{Ticker: "VALE3", Setup: chart.Setup{Name: chart.RSIDivergence, Direction: chart.Bearish, Date: tuesday, Level: &level, Status: chart.SetupPending}},
		{Ticker: "VALE3", Setup: chart.Setup{Name: chart.RSIEarlyBreakout, Direction: chart.Bullish, Date: monday.AddDate(0, 0, -3),
			Level: &level, Status: chart.SetupConfirmed, ConfirmedOn: &tuesday}},
		{Ticker: "VALE3", Setup: chart.Setup{Name: chart.BollingerReentry, Direction: chart.Bullish, Date: monday}},
	}}
	got := watch.Check(watch.Item{Ticker: "VALE3"}, alerts.DefaultRule, session)
	if len(got) != 2 || got[0].Kind != alerts.Detected || got[0].Setup != chart.RSIDivergence || *got[0].Level != 30 ||
		got[1].Kind != alerts.Confirmed || !got[1].ConfirmedOn.Equal(tuesday) || !got[1].Date.Equal(monday.AddDate(0, 0, -3)) {
		t.Errorf("Check() = %+v", got)
	}
	if got := watch.Check(watch.Item{Ticker: "VALE3"}, alerts.Rule{RuleInput: alerts.RuleInput{WatchLevels: true}}, session); len(got) != 0 {
		t.Errorf("a rule without setups: %+v", got)
	}
}

func TestANewIdeaIsToldOnce(t *testing.T) {
	session := watch.Session{Date: tuesday, Ideas: []watch.Idea{idea("fence", -0.4), idea("thl", 0.5)}, Earlier: []watch.Idea{idea("thl", 0.6)}}
	got := watch.Check(watch.Item{Ticker: "BOVA11"}, alerts.DefaultRule, session)
	if len(got) != 1 || got[0].Kind != alerts.IdeaNew || got[0].Structure != "fence" || *got[0].Cost != -0.4 ||
		!got[0].Expiry.Equal(time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Check() = %+v", got)
	}
	// A session without ideas before tells nothing: the ideas may not have been made then.
	session.Earlier = nil
	if got := watch.Check(watch.Item{Ticker: "BOVA11"}, alerts.DefaultRule, session); len(got) != 0 {
		t.Errorf("no ideas before: %+v", got)
	}
}

func TestAnEntryIsToldWhenAnIdeaReachesIt(t *testing.T) {
	item := watch.Item{Ticker: "BOVA11", Entries: []watch.Entry{{Structure: "fence", Target: -0.3, UpdatedAt: monday.Add(-time.Hour)}},
		UpdatedAt: monday.Add(-time.Hour)}
	rule := alerts.Rule{RuleInput: alerts.RuleInput{WatchLevels: true}}
	session := watch.Session{Date: tuesday, Ideas: []watch.Idea{idea("fence", -0.4)}, Earlier: []watch.Idea{idea("fence", -0.2)}}
	got := watch.Check(item, rule, session)
	if len(got) != 1 || got[0].Kind != alerts.EntryReached || *got[0].Cost != -0.4 || *got[0].Level != -0.3 || got[0].Structure != "fence" {
		t.Fatalf("Check() = %+v", got)
	}
	session.Earlier = []watch.Idea{idea("fence", -0.35)}
	if got := watch.Check(item, rule, session); len(got) != 0 {
		t.Errorf("reached the session before: %+v", got)
	}
	session.Earlier = nil
	if got := watch.Check(item, rule, session); len(got) != 1 {
		t.Errorf("no idea before: %+v", got)
	}
	session.Ideas = []watch.Idea{idea("fence", -0.1)}
	if got := watch.Check(item, rule, session); len(got) != 0 {
		t.Errorf("an idea short of the entry: %+v", got)
	}
}
