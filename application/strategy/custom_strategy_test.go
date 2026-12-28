package strategy_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// customs keeps the strategies admins built in memory.
type customs struct {
	saved []strategy.CustomStrategy
}

func (c *customs) List(ctx context.Context) ([]strategy.CustomStrategy, error) {
	if ctx.Value(inTenant{}) == nil {
		return nil, errors.New("customs are read in a transaction")
	}
	return slices.Clone(c.saved), nil
}

func (c *customs) Get(ctx context.Context, key strategy.Structure) (strategy.CustomStrategy, error) {
	for _, s := range c.saved {
		if s.Key == key {
			return s, nil
		}
	}
	return strategy.CustomStrategy{}, strategy.ErrCustomNotFound
}

func (c *customs) Save(ctx context.Context, s strategy.CustomStrategy) error {
	if ctx.Value(inTenant{}) == nil {
		return errors.New("customs are saved in a transaction")
	}
	for i := range c.saved {
		if c.saved[i].ID == s.ID {
			c.saved[i] = s
			return nil
		}
	}
	c.saved = append(c.saved, s)
	return nil
}

func (c *customs) Delete(ctx context.Context, key strategy.Structure) (bool, error) {
	n := len(c.saved)
	c.saved = slices.DeleteFunc(c.saved, func(s strategy.CustomStrategy) bool { return s.Key == key })
	return len(c.saved) < n, nil
}

func spread() strategy.Template {
	return strategy.Template{
		Legs: []strategy.LegTemplate{
			{Side: strategy.Buy, Instrument: strategy.Call, Ratio: 1, Strike: strategy.AtTheMoney},
			{Side: strategy.Sell, Instrument: strategy.Call, Ratio: 1, Strike: strategy.FromLeg, From: 0, Value: 0.1},
		},
		Regimes: []chart.Regime{chart.Uptrend},
		Expiry:  strategy.Window{Nearest: 5, Typical: 21, Farthest: 45},
	}
}

func TestAnAdminBuildsChangesAndDeletesAStrategy(t *testing.T) {
	stored, rec, tx := &customs{}, &recorder{}, &transactor{}
	create := appstrategy.NewCreateCustomStrategy(tx, stored, rec, clock{})
	built, err := create.Execute(context.Background(), appstrategy.CustomStrategyInput{Name: "  Trava de alta  ", Enabled: true,
		Template: spread(), Origin: admin})
	if err != nil {
		t.Fatal(err)
	}
	if !strategy.IsCustom(built.Key) || built.Name != "Trava de alta" || len(stored.saved) != 1 || tx.tenants[0] != settings.SystemTenant {
		t.Fatalf("built %+v", built)
	}
	if len(rec.events) != 1 || rec.events[0].Type != "strategy.custom.created" || rec.events[0].EntityURI != "urn:b3lab:strategy:custom:"+built.ID.String() {
		t.Fatalf("events = %+v", rec.events)
	}

	// The list shows it after the strategies of the engine, and the engine
	// reads it while it is on.
	list := appstrategy.NewListStrategies(tx, &configs{}, stored)
	all, err := list.List(context.Background())
	if err != nil || len(all) != len(strategy.Catalog())+1 || all[len(all)-1].Custom == nil || all[len(all)-1].Family != strategy.Built {
		t.Fatalf("list = %d, %v", len(all), err)
	}
	if one, err := list.Get(context.Background(), built.Key); err != nil || one.Custom.Name != "Trava de alta" {
		t.Errorf("get = %+v, %v", one, err)
	}
	if _, err := list.Get(context.Background(), "custom_zzzzzzzz"); !errors.Is(err, strategy.ErrUnknownStrategy) {
		t.Errorf("unknown = %v", err)
	}
	source := appstrategy.RuleSource{Settings: settingsStub{}, Customs: stored}
	if rules, err := source.Rules(context.Background(), tx); err != nil || len(rules.Customs) != 1 {
		t.Errorf("rules carry %d customs, %v", len(rules.Customs), err)
	}

	change := appstrategy.NewChangeCustomStrategy(tx, stored, rec, clock{})
	changed, err := change.Execute(context.Background(), built.Key, appstrategy.CustomStrategyInput{Name: "Trava", Enabled: false,
		Template: spread(), Origin: admin})
	if err != nil || changed.ID != built.ID || changed.Key != built.Key || changed.Enabled || rec.events[1].Type != "strategy.custom.changed" {
		t.Fatalf("changed %+v, %v", changed, err)
	}
	if rules, _ := source.Rules(context.Background(), tx); len(rules.Customs) != 0 {
		t.Error("the engine reads a custom strategy turned off")
	}
	bad := spread()
	bad.Legs[0].Ratio = 0
	var invalid *strategy.InvalidCustomError
	if _, err := change.Execute(context.Background(), built.Key, appstrategy.CustomStrategyInput{Name: "Trava", Template: bad}); !errors.As(err, &invalid) ||
		invalid.Field != "legs.0.ratio" {
		t.Errorf("invalid = %v", err)
	}
	if _, err := change.Execute(context.Background(), strategy.ShortStrangle, appstrategy.CustomStrategyInput{Name: "x"}); !errors.Is(err, strategy.ErrBuiltIn) {
		t.Errorf("built-in = %v", err)
	}

	remove := appstrategy.NewDeleteCustomStrategy(tx, stored, rec, clock{})
	if err := remove.Execute(context.Background(), built.Key, admin); err != nil || len(stored.saved) != 0 || rec.events[2].Type != "strategy.custom.deleted" {
		t.Fatalf("delete = %v, %d events", err, len(rec.events))
	}
	if err := remove.Execute(context.Background(), built.Key, admin); !errors.Is(err, strategy.ErrCustomNotFound) || len(rec.events) != 3 {
		t.Errorf("delete again = %v", err)
	}
	if err := remove.Execute(context.Background(), strategy.BullCallSpread, admin); !errors.Is(err, strategy.ErrBuiltIn) {
		t.Errorf("delete a built-in = %v", err)
	}
}

func TestCustomStrategiesHaveALimit(t *testing.T) {
	stored := &customs{}
	for range strategy.MaxCustomStrategies {
		id := uuid.New()
		stored.saved = append(stored.saved, strategy.CustomStrategy{ID: id, Key: strategy.NewCustomKey(id)})
	}
	rec := &recorder{}
	_, err := appstrategy.NewCreateCustomStrategy(&transactor{}, stored, rec, clock{}).Execute(context.Background(),
		appstrategy.CustomStrategyInput{Name: "One more", Template: spread(), Origin: admin})
	if !errors.Is(err, strategy.ErrTooManyCustom) || len(rec.events) != 0 {
		t.Errorf("err = %v, events %d", err, len(rec.events))
	}
}

// ladder trades calls from 30 to 50 on one expiry.
type ladder struct{ marketData }

func (l *ladder) OptionsOn(ctx context.Context, ticker string, date time.Time) ([]market.OptionQuote, error) {
	if ctx.Value(inTenant{}) == nil {
		return nil, errors.New("options are read in a tenant transaction")
	}
	jan := calendar.Date(2027, 1, 15)
	var out []market.OptionQuote
	for strike := 30.0; strike <= 50; strike += 2 {
		price := math.Max(10-0.5*(strike-30), 0.05)
		delta := math.Max(0.02, math.Min(0.98, 0.5-(strike-40)/20))
		out = append(out, market.OptionQuote{Ticker: fmt.Sprintf("ABCDA%.0f", strike), Underlying: ticker, Date: date, Expiry: jan, Kind: pricing.Call,
			Strike: strike, Close: price, Volume: 1e5, Trades: 50, Valuation: &market.Valuation{Volatility: 0.3, Greeks: pricing.Greeks{Delta: delta}}})
	}
	return out, nil
}

func TestAPreviewTriesOnlyTheTemplate(t *testing.T) {
	volatility := 0.3
	up := &chart.Analysis{Regime: chart.Uptrend}
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	preview := func(a analyser, template strategy.Template) (appstrategy.Preview, error) {
		return appstrategy.NewPreviewCustomStrategy(&transactor{}, a, &ladder{}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{}, nil).
			Execute(context.Background(), appstrategy.PreviewInput{User: user, Ticker: "ABCD4", Template: template})
	}
	got, err := preview(analyser{volatility: &volatility, chart: up}, spread())
	if err != nil || !got.Called || got.Key.Regime != chart.Uptrend || len(got.Ideas) == 0 {
		t.Fatalf("preview = %+v, %v", got, err)
	}
	for _, idea := range got.Ideas {
		if !strategy.IsCustom(idea.Structure) {
			t.Errorf("the preview built %s", idea.Structure)
		}
	}
	down := spread()
	down.Regimes = []chart.Regime{chart.Downtrend}
	if got, err := preview(analyser{volatility: &volatility, chart: up}, down); err != nil || got.Called || len(got.Ideas) != 0 {
		t.Errorf("out of its regime = %+v, %v", got, err)
	}
	bad := spread()
	bad.Legs = nil
	if _, err := preview(analyser{volatility: &volatility, chart: up}, bad); !errors.Is(err, strategy.ErrInvalidCustom) {
		t.Errorf("invalid = %v", err)
	}
}

type records struct {
	session time.Time
	counts  map[strategy.Structure]strategy.Record
}

func (f records) Records(ctx context.Context) (time.Time, map[strategy.Structure]strategy.Record, error) {
	if ctx.Value(inTenant{}) == nil {
		return time.Time{}, nil, errors.New("records are read in a transaction")
	}
	return f.session, f.counts, nil
}

func TestTheCatalogTellsTheIdeasAndTheWinsOfEachStrategy(t *testing.T) {
	session := calendar.Date(2026, 12, 18)
	stored := &customs{}
	id := uuid.New()
	stored.saved = []strategy.CustomStrategy{{ID: id, Key: strategy.NewCustomKey(id), Name: "Trava", Template: spread()}}
	counts := map[strategy.Structure]strategy.Record{
		strategy.ShortPut:   {Ideas: 12, Settled: 40, Won: 30},
		stored.saved[0].Key: {Ideas: 2},
	}
	list := appstrategy.NewListStrategies(&transactor{}, &configs{}, stored).WithRecords(records{session, counts})
	all, err := list.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		want, ok := counts[e.Structure]
		if !ok {
			want = strategy.Record{}
		}
		if e.Record == nil || !e.Record.Session.Equal(session) || e.Record.Ideas != want.Ideas || e.Record.Won != want.Won ||
			e.Record.Settled != want.Settled {
			t.Errorf("%s: tally %+v, want %+v", e.Structure, e.Record, want)
		}
	}
	one, err := list.Get(context.Background(), strategy.ShortPut)
	if err != nil || one.Record == nil || one.Record.Won != 30 {
		t.Errorf("get = %+v, %v", one.Record, err)
	}
	// Without scenarios yet, there is no tally.
	plain, _ := appstrategy.NewListStrategies(&transactor{}, &configs{}, stored).List(context.Background())
	if plain[0].Record != nil {
		t.Errorf("tally without a source = %+v", plain[0].Record)
	}
}
