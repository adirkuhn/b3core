package journal_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	appjournal "github.com/adirkuhn/b3core/application/journal"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/strategy"
)

var (
	monday  = calendar.Date(2026, 12, 21)
	tuesday = calendar.Date(2026, 12, 22)
	expiry  = calendar.Date(2027, 1, 15)
)

type inTenant struct{}

type transactor struct{}

func (transactor) WithTenant(ctx context.Context, _ uuid.UUID, fn func(ctx context.Context) error) error {
	return fn(context.WithValue(ctx, inTenant{}, true))
}

type clock struct{}

func (clock) Now() time.Time { return tuesday.Add(20 * time.Hour) }

type recorder struct{ events []events.Event }

func (r *recorder) Record(ctx context.Context, e events.Event) error {
	if ctx.Value(inTenant{}) == nil {
		return errors.New("events are recorded in the transaction")
	}
	r.events = append(r.events, e)
	return nil
}

func (r *recorder) types() []string {
	out := make([]string, len(r.events))
	for i, e := range r.events {
		out[i] = e.Type
	}
	return out
}

type trades struct {
	journal.Trades
	trade  journal.Trade
	saved  []journal.Trade
	locked bool
}

func (f *trades) FindForUpdate(ctx context.Context, userID, id uuid.UUID) (journal.Trade, error) {
	if ctx.Value(inTenant{}) == nil {
		return journal.Trade{}, errors.New("trades are read in a tenant transaction")
	}
	if userID != f.trade.UserID || id != f.trade.ID {
		return journal.Trade{}, journal.ErrNotFound
	}
	f.locked = true
	return f.trade, nil
}

func (f *trades) Save(ctx context.Context, t journal.Trade) error {
	if !f.locked {
		return errors.New("a trade is saved after it is locked")
	}
	f.saved = append(f.saved, t)
	f.trade = t
	return nil
}

func (f *trades) Find(_ context.Context, userID, id uuid.UUID) (journal.Trade, error) {
	if userID != f.trade.UserID || id != f.trade.ID {
		return journal.Trade{}, journal.ErrNotFound
	}
	return f.trade, nil
}

type marks struct{ asked [][]journal.Contract }

func (m *marks) LastCloses(ctx context.Context, contracts []journal.Contract) (map[journal.Contract]journal.Mark, error) {
	if ctx.Value(inTenant{}) == nil {
		return nil, errors.New("closes are read in a tenant transaction")
	}
	m.asked = append(m.asked, contracts)
	out := map[journal.Contract]journal.Mark{}
	for _, c := range contracts {
		out[c] = journal.Mark{Price: 9000, Day: tuesday}
	}
	return out, nil
}

func setup(t *testing.T) (identity.Identity, *trades, *recorder, appjournal.Store) {
	t.Helper()
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	s := strategy.Suggestion{ID: uuid.New(), UserID: user.UserID, Date: monday, Key: strategy.Key{Underlying: "ABCD4", Structure: strategy.BullPutSpread},
		Idea: strategy.Idea{Structure: strategy.BullPutSpread, Expiry: expiry, Legs: strategy.Position{
			{Side: strategy.Sell, Instrument: strategy.Put, Ticker: "ABCDM300", Strike: 30, Price: 1.2, Quantity: 1},
			{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "ABCDM280", Strike: 28, Price: 0.5, Quantity: 1}}}}
	trade, err := journal.OpenTrade(s, journal.Entry{Quantity: 100, Day: monday, Legs: []journal.LegEntry{
		{Ticker: "ABCDM300", Side: strategy.Sell, Quantity: 100, Price: 12500},
		{Ticker: "ABCDM280", Side: strategy.Buy, Quantity: 100, Price: 4500}}}, monday, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	store, recorded := &trades{trade: trade}, &recorder{}
	return user, store, recorded, appjournal.Store{Transactor: transactor{}, Trades: store, Recorder: recorded, Clock: clock{}}
}

func TestAdjustTrade(t *testing.T) {
	user, store, recorded, s := setup(t)
	uc := appjournal.NewAdjustTrade(s)
	input := appjournal.AdjustTradeInput{User: user, Origin: originOf(user), TradeID: store.trade.ID, Adjustment: journal.Adjustment{Quantity: 100, Day: monday,
		Legs: []journal.LegAdjustment{{Quantity: 100, Price: 13000}, {Quantity: 100, Price: 4000}}}}
	trade, err := uc.Execute(context.Background(), input)
	if err != nil || trade.EntryPrice != -0.9 || len(store.saved) != 1 {
		t.Fatalf("trade = %+v, %v", trade, err)
	}
	if got := recorded.types(); len(got) != 1 || got[0] != "journal.trade.adjusted" {
		t.Errorf("events = %v", got)
	}
	input.User.UserID = uuid.New()
	if _, err := uc.Execute(context.Background(), input); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("adjusted the trade of another user: %v", err)
	}
}

func TestCloseAndReopenLegs(t *testing.T) {
	user, store, recorded, s := setup(t)
	closeLeg, reopen := appjournal.NewCloseLeg(s), appjournal.NewReopenLeg(s)
	for _, n := range []int{1, 2} {
		_, err := closeLeg.Execute(context.Background(), appjournal.CloseLegInput{User: user, Origin: originOf(user), TradeID: store.trade.ID, Position: n,
			Exit: journal.LegExit{Price: 1000, Day: tuesday}, Reason: journal.Manual})
		if err != nil {
			t.Fatal(err)
		}
	}
	if store.trade.Exit == nil {
		t.Fatal("the last leg closes the trade")
	}
	if _, err := reopen.Execute(context.Background(), appjournal.ReopenLegInput{User: user, Origin: originOf(user), TradeID: store.trade.ID, Position: 2}); err != nil {
		t.Fatal(err)
	}
	want := []string{"journal.trade.leg_closed", "journal.trade.leg_closed", "journal.trade.closed", "journal.trade.leg_reopened"}
	got := recorded.types()
	if len(got) != len(want) {
		t.Fatalf("events = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("events = %v", got)
		}
	}
	if store.trade.Exit != nil || store.trade.Legs[1].Exit != nil {
		t.Errorf("trade = %+v", store.trade)
	}
}

func TestBrowseMarksTheOpenLegs(t *testing.T) {
	user, store, _, _ := setup(t)
	m := &marks{}
	found, err := appjournal.NewBrowse(transactor{}, store, m).Find(context.Background(), user, store.trade.ID)
	if err != nil || len(m.asked) != 1 || len(m.asked[0]) != 2 || len(found.Marks) != 2 {
		t.Fatalf("found = %+v, %v, %v", found, err, m.asked)
	}
	if v := found.Value(found.Marks); v.Open == nil {
		t.Errorf("value = %+v", v)
	}
}

func originOf(user identity.Identity) events.Origin {
	return events.Origin{ActorURI: identity.URI(user.UserID), CorrelationID: uuid.New()}
}

func (f *trades) SavePlan(_ context.Context, t journal.Trade) error {
	if !f.locked {
		return errors.New("a plan is saved after the trade is locked")
	}
	f.saved = append(f.saved, t)
	return nil
}

type closes float64

func (c closes) Bars(ctx context.Context, ticker string, _ time.Time, _ int) ([]market.AssetBar, error) {
	if ctx.Value(inTenant{}) == nil || ticker != "ABCD4" {
		return nil, errors.New("bars of the share in the transaction")
	}
	return []market.AssetBar{{Bar: chart.Bar{Date: tuesday, Close: float64(c)}}}, nil
}

func TestPlanTrade(t *testing.T) {
	user, store, recorded, s := setup(t)
	uc := appjournal.NewPlanTrade(s, closes(31))
	input := appjournal.PlanTradeInput{User: user, TradeID: store.trade.ID, Origin: originOf(user), Plan: journal.PlanInput{StopLoss: new(80.0)}}
	trade, err := uc.Execute(context.Background(), input)
	if err != nil || trade.Plan == nil || *trade.Plan.StopLoss != 80 || len(store.saved) != 1 {
		t.Fatalf("trade = %+v, %v", trade, err)
	}
	if got := recorded.types(); len(got) != 1 || got[0] != "journal.trade.planned" {
		t.Errorf("events = %v", got)
	}
	input.Plan = journal.PlanInput{TakeProfit: new(10.0)}
	if _, err := uc.Execute(context.Background(), input); !errors.Is(err, journal.ErrStopRequired) {
		t.Errorf("a credit spread without a stop: %v", err)
	}
	input.User.UserID = uuid.New()
	if _, err := uc.Execute(context.Background(), input); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("planned the trade of another user: %v", err)
	}
}
