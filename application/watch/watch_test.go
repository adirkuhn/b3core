package watch_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	appmarket "github.com/adirkuhn/b3core/application/market"
	appwatch "github.com/adirkuhn/b3core/application/watch"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
)

var (
	monday  = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	tuesday = time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	origin  = events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
)

type clock struct{ at time.Time }

func (c clock) Now() time.Time { return c.at }

// world keeps every port in memory and checks that each runs in a tenant.
type world struct {
	tenant  *uuid.UUID
	items   map[uuid.UUID]map[uuid.UUID][]watch.Item // tenant, user
	rules   map[uuid.UUID][]alerts.Rule
	notes   map[uuid.UUID][]alerts.Notification
	bars    map[string][]market.AssetBar
	signals []chart.Signal
	ideas   map[time.Time][]strategy.Scenario
	done    map[jobs.Name][]time.Time
	events  []events.Event
}

func newWorld() *world {
	return &world{items: map[uuid.UUID]map[uuid.UUID][]watch.Item{}, rules: map[uuid.UUID][]alerts.Rule{},
		notes: map[uuid.UUID][]alerts.Notification{}, bars: map[string][]market.AssetBar{}, ideas: map[time.Time][]strategy.Scenario{},
		done: map[jobs.Name][]time.Time{}}
}

func (w *world) WithTenant(ctx context.Context, tenant uuid.UUID, fn func(context.Context) error) error {
	if w.tenant != nil {
		return errors.New("nested transaction")
	}
	w.tenant = &tenant
	defer func() { w.tenant = nil }()
	return fn(ctx)
}

func (w *world) in() uuid.UUID {
	if w.tenant == nil {
		panic("outside a transaction")
	}
	return *w.tenant
}

func (w *world) List(_ context.Context, user uuid.UUID) ([]watch.Item, error) {
	return w.items[w.in()][user], nil
}
func (w *world) All(context.Context) (map[uuid.UUID][]watch.Item, error) { return w.items[w.in()], nil }
func (w *world) Save(_ context.Context, owner watch.Owner, item watch.Item) (watch.Item, error) {
	if w.in() != owner.TenantID {
		return watch.Item{}, errors.New("another tenant")
	}
	if w.items[owner.TenantID] == nil {
		w.items[owner.TenantID] = map[uuid.UUID][]watch.Item{}
	}
	item.UpdatedAt = time.Now()
	w.items[owner.TenantID][owner.UserID] = append(w.items[owner.TenantID][owner.UserID], item)
	return item, nil
}
func (w *world) Remove(_ context.Context, user uuid.UUID, ticker string) (bool, error) {
	items := w.items[w.in()][user]
	for i, item := range items {
		if item.Ticker == ticker {
			w.items[w.in()][user] = append(items[:i], items[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}
func (w *world) SaveEntry(_ context.Context, owner watch.Owner, ticker string, e watch.Entry) (watch.Entry, error) {
	for i, item := range w.items[w.in()][owner.UserID] {
		if item.Ticker == ticker {
			w.items[w.in()][owner.UserID][i].Entries = append(item.Entries, e)
			return e, nil
		}
	}
	return watch.Entry{}, watch.ErrNotFound
}
func (w *world) RemoveEntry(context.Context, uuid.UUID, string, strategy.Structure) (bool, error) {
	w.in()
	return false, nil
}
func (w *world) Tenants(context.Context) ([]uuid.UUID, error) {
	if w.in() != settings.SystemTenant {
		return nil, errors.New("tenants are found from the system tenant")
	}
	var out []uuid.UUID
	for t := range w.items {
		out = append(out, t)
	}
	return out, nil
}
func (w *world) Rules(context.Context) ([]alerts.Rule, error) { return w.rules[w.in()], nil }
func (w *world) AddNotification(_ context.Context, tenant uuid.UUID, n alerts.Notification) (bool, error) {
	if w.in() != tenant {
		return false, errors.New("another tenant")
	}
	for _, o := range w.notes[tenant] {
		if o.UserID == n.UserID && o.Kind == n.Kind && o.Ticker == n.Ticker && o.Date.Equal(n.Date) && o.Structure == n.Structure &&
			o.Mark == n.Mark && o.Setup == n.Setup {
			return false, nil
		}
	}
	w.notes[tenant] = append(w.notes[tenant], n)
	return true, nil
}
func (w *world) Bars(_ context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error) {
	w.in()
	var out []market.AssetBar
	for _, b := range w.bars[ticker] {
		if !b.Date.After(to) {
			out = append(out, b)
		}
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}
func (w *world) Session(_ context.Context, date time.Time, tickers []string) ([]chart.Signal, error) {
	w.in()
	return w.signals, nil
}
func (w *world) Ideas(_ context.Context, date time.Time, _ []string) ([]strategy.Scenario, error) {
	w.in()
	return w.ideas[date], nil
}
func (w *world) Done(_ context.Context, job jobs.Name, _ time.Time) ([]time.Time, error) {
	w.in()
	return w.done[job], nil
}
func (w *world) Record(_ context.Context, e events.Event) error {
	w.in()
	w.events = append(w.events, e)
	return nil
}

// signals lists the recent signals of the scan.
type signals struct{ *world }

func (s signals) List(context.Context, chart.SignalFilter) ([]chart.ListedSignal, int, error) {
	s.in()
	var out []chart.ListedSignal
	for _, sig := range s.world.signals {
		out = append(out, chart.ListedSignal{Signal: sig})
	}
	return out, len(out), nil
}

func deps(w *world, at time.Time) appwatch.Deps {
	return appwatch.Deps{Transactor: w, Items: w, Notifications: w, Bars: w, Signals: signals{w}, Ideas: w, Recorder: w, Clock: clock{at}}
}

func bar(ticker string, day time.Time, low, high float64) market.AssetBar {
	return market.AssetBar{Asset: market.Asset{Ticker: ticker}, Bar: chart.Bar{Date: day, Low: low, High: high, Close: (low + high) / 2}}
}

func scenario(underlying string, s strategy.Structure, day time.Time, cost float64) strategy.Scenario {
	return strategy.Scenario{Key: strategy.Key{Underlying: underlying, Structure: s}, Date: day, Expiry: day.AddDate(0, 1, 0),
		Legs: strategy.Position{{Side: strategy.Buy, Instrument: strategy.Call, Strike: 10, Price: cost, Quantity: 1}},
		Idea: &strategy.Idea{Structure: s, ProbTheoretical: 0.5}}
}

func TestAShareIsWatched(t *testing.T) {
	w := newWorld()
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	w.bars["PETR4"] = []market.AssetBar{bar("PETR4", monday, 35, 37)}
	uc := appwatch.NewWatchlist(deps(w, tuesday.Add(20*time.Hour)))
	got, err := uc.Save(t.Context(), appwatch.SaveItemInput{User: user, Ticker: "PETR4", BuyBelow: new(36.0), Origin: origin})
	if err != nil || got.Ticker != "PETR4" || len(w.events) != 1 || w.events[0].Type != "watch.item.saved" {
		t.Fatalf("Save() = %+v, %v, events %+v", got, err, w.events)
	}
	if _, err := uc.Save(t.Context(), appwatch.SaveItemInput{User: user, Ticker: "NONE3", Origin: origin}); !errors.Is(err, watch.ErrUnknownAsset) {
		t.Errorf("an unknown share: %v", err)
	}
	if _, err := uc.Save(t.Context(), appwatch.SaveItemInput{User: user, Ticker: "PETR4", BuyBelow: new(-1.0), Origin: origin}); !errors.Is(err, watch.ErrInvalid) {
		t.Errorf("a bad level: %v", err)
	}
	if _, err := uc.SaveEntry(t.Context(), appwatch.SaveEntryInput{User: user, Ticker: "PETR4", Structure: "fence", Target: -0.3, Origin: origin}); err != nil ||
		len(w.events) != 2 || w.events[1].Type != "watch.entry.saved" {
		t.Errorf("SaveEntry() = %v, %+v", err, w.events)
	}
	if err := uc.Remove(t.Context(), user, "VALE3", origin); !errors.Is(err, watch.ErrNotFound) {
		t.Errorf("Remove() of a share not watched = %v", err)
	}
	if err := uc.RemoveEntry(t.Context(), user, "PETR4", "thl", origin); !errors.Is(err, watch.ErrNotFound) {
		t.Errorf("RemoveEntry() of a structure not followed = %v", err)
	}
	if err := uc.Remove(t.Context(), user, "PETR4", origin); err != nil || w.events[len(w.events)-1].Type != "watch.item.removed" {
		t.Errorf("Remove() = %v", err)
	}
}

func TestTheWatchlistShowsTheLastSession(t *testing.T) {
	w := newWorld()
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	w.items[user.TenantID] = map[uuid.UUID][]watch.Item{user.UserID: {{Ticker: "BOVA11"}}}
	w.bars["BOVA11"] = []market.AssetBar{bar("BOVA11", monday, 120, 122), bar("BOVA11", tuesday, 121, 124)}
	w.ideas[tuesday] = []strategy.Scenario{scenario("BOVA11", "fence", tuesday, 0.2), scenario("BOVA11", "thl", tuesday, 0.4)}
	w.ideas[tuesday][1].Idea.ProbTheoretical = 0.7
	w.signals = []chart.Signal{{Ticker: "BOVA11", Setup: chart.Setup{Name: chart.RSIDivergence, Date: monday}}, {Ticker: "VALE3"}}
	got, err := appwatch.NewWatchlist(deps(w, tuesday.Add(22*time.Hour))).List(t.Context(), user)
	if err != nil || len(got) != 1 || got[0].Last == nil || !got[0].Last.Date.Equal(tuesday) || got[0].Before == nil ||
		len(got[0].Ideas) != 2 || got[0].Ideas[0].Structure != "thl" || len(got[0].Signals) != 1 {
		t.Errorf("List() = %+v, %v", got, err)
	}
}

func TestTheSessionIsReadyAfterTheSignalsAndTheIdeas(t *testing.T) {
	w := newWorld()
	uc := appwatch.NewReady(w, w, w, clock{tuesday.Add(22 * time.Hour)})
	w.done[jobs.Signals] = []time.Time{tuesday}
	if _, err := uc.Execute(t.Context(), appmarket.ImportInput{Date: tuesday, Origin: origin}); !errors.Is(err, market.ErrNotPublished) || len(w.events) != 0 {
		t.Errorf("without ideas: %v, %+v", err, w.events)
	}
	w.done[jobs.Scenarios] = []time.Time{monday, tuesday}
	if _, err := uc.Execute(t.Context(), appmarket.ImportInput{Date: tuesday, Origin: origin}); err != nil || len(w.events) != 1 ||
		w.events[0].Type != events.TypeSessionAnalysed || w.events[0].TenantID != settings.SystemTenant {
		t.Errorf("ready: %v, %+v", err, w.events)
	}
}

func TestACheckTellsEachUserOnce(t *testing.T) {
	w := newWorld()
	tenant, ana, rui := uuid.New(), uuid.New(), uuid.New()
	long := tuesday.AddDate(0, 0, -10)
	w.items[tenant] = map[uuid.UUID][]watch.Item{
		ana: {{Ticker: "PETR4", BuyBelow: new(36.0), UpdatedAt: long}},
		rui: {{Ticker: "BOVA11", Entries: []watch.Entry{{Structure: "fence", Target: 0.25, UpdatedAt: long}}, UpdatedAt: long}},
	}
	// Ana asks for Telegram; Rui has no rule and hears about all, in the site.
	w.rules[tenant] = []alerts.Rule{{UserID: ana, RuleInput: alerts.RuleInput{WatchLevels: true, Telegram: true}}}
	w.bars["PETR4"] = []market.AssetBar{bar("PETR4", monday, 36.5, 37), bar("PETR4", tuesday, 35.8, 36.9)}
	w.bars["BOVA11"] = []market.AssetBar{bar("BOVA11", monday, 120, 122), bar("BOVA11", tuesday, 121, 124)}
	w.ideas[monday] = []strategy.Scenario{scenario("BOVA11", "fence", monday, 0.3)}
	w.ideas[tuesday] = []strategy.Scenario{scenario("BOVA11", "fence", tuesday, 0.2), scenario("BOVA11", "thl", tuesday, 0.4)}
	uc := appwatch.NewCheck(deps(w, tuesday.Add(23*time.Hour)))
	if err := uc.Execute(t.Context(), tuesday, origin); err != nil {
		t.Fatal(err)
	}
	notes := w.notes[tenant]
	kinds := map[alerts.Kind]uuid.UUID{}
	for _, n := range notes {
		kinds[n.Kind] = n.UserID
		if n.ID == uuid.Nil || n.CreatedAt.IsZero() {
			t.Errorf("note %+v", n)
		}
	}
	if len(notes) != 3 || kinds[alerts.LevelReached] != ana || kinds[alerts.EntryReached] != rui || kinds[alerts.IdeaNew] != rui {
		t.Errorf("notes = %+v", notes)
	}
	var telegram, checked int
	for _, e := range w.events {
		switch e.Type {
		case events.TypeNotificationCreated:
			telegram++
		case "watch.session.checked":
			checked++
		}
	}
	if telegram != 1 || checked != 1 {
		t.Errorf("events = %+v", w.events)
	}
	if err := uc.Execute(t.Context(), tuesday, origin); err != nil || len(w.notes[tenant]) != 3 || len(w.events) != 3 {
		t.Errorf("again: %v, %d notes, %d events", err, len(w.notes[tenant]), len(w.events))
	}
}

type quotes map[string]market.DelayedQuote

func (q quotes) DelayedQuotes(_ context.Context, tickers []string) (map[string]market.DelayedQuote, error) {
	out := map[string]market.DelayedQuote{}
	for _, t := range tickers {
		if v, ok := q[t]; ok {
			out[t] = v
		}
	}
	return out, nil
}

func TestTheQuotesOfTheSessionPriceTheEntries(t *testing.T) {
	w := newWorld()
	tenant, ana := uuid.New(), uuid.New()
	// Tuesday at 14:20 in São Paulo: the ideas are those of Monday.
	now := time.Date(2026, 12, 22, 17, 20, 0, 0, time.UTC)
	fence := strategy.Scenario{Key: strategy.Key{Underlying: "PETR4", Structure: strategy.Fence}, Date: monday, Expiry: monday.AddDate(0, 1, 0),
		Legs: strategy.Position{
			{Side: strategy.Buy, Instrument: strategy.Stock, Ticker: "PETR4", Price: 30, Quantity: 1},
			{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "PETRA320", Strike: 32, Price: 1, Quantity: 1},
			{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "PETRM280", Strike: 28, Price: 0.5, Quantity: 1}},
		Idea: &strategy.Idea{Structure: strategy.Fence, ProbTheoretical: 0.5}}
	collar := fence
	collar.Key.Structure, collar.Legs = strategy.Collar, strategy.Position{{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "PETRM300", Price: 1, Quantity: 1}}
	w.ideas[monday] = []strategy.Scenario{fence, collar}
	w.items[tenant] = map[uuid.UUID][]watch.Item{ana: {{Ticker: "PETR4", Entries: []watch.Entry{
		{Structure: strategy.Fence, Target: 29, UpdatedAt: monday}, {Structure: strategy.Collar, Target: 5, UpdatedAt: monday}}}}}
	w.rules[tenant] = []alerts.Rule{{UserID: ana, RuleInput: alerts.RuleInput{Telegram: true, WatchLevels: true}}}
	fresh := now.Add(-16 * time.Minute)
	d := deps(w, now)
	d.Quotes = quotes{
		"PETR4":    {Ticker: "PETR4", Price: 29.5, FetchedAt: fresh},
		"PETRA320": {Ticker: "PETRA320", Price: 1.2, FetchedAt: fresh},
		"PETRM280": {Ticker: "PETRM280", Price: 0.6, FetchedAt: fresh},
		// The collar has a quote of Monday only.
		"PETRM300": {Ticker: "PETRM300", Price: 0.1, FetchedAt: monday.Add(20 * time.Hour)},
	}
	uc := appwatch.NewCheckQuotes(d)
	if err := uc.Execute(t.Context(), origin); err != nil {
		t.Fatal(err)
	}
	notes := w.notes[tenant]
	// 29.5 - 1.2 + 0.6 = 28.9, within the entry of 29.
	if len(notes) != 1 || notes[0].Kind != alerts.EntryReached || notes[0].Structure != "fence" || *notes[0].Cost != 28.9 || *notes[0].Level != 29 ||
		!notes[0].Date.Equal(tuesday) || notes[0].Source != alerts.DelayedB3 || !notes[0].QuotedAt.Equal(fresh) || notes[0].UserID != ana {
		t.Fatalf("notes = %+v", notes)
	}
	types := map[string]int{}
	for _, e := range w.events {
		types[e.Type]++
	}
	if types[events.TypeNotificationCreated] != 1 || types["watch.quotes.checked"] != 1 {
		t.Errorf("events = %v", types)
	}
	// Once a day; and nothing on a day without a session.
	if err := uc.Execute(t.Context(), origin); err != nil || len(w.notes[tenant]) != 1 {
		t.Errorf("again: %v, %d", err, len(w.notes[tenant]))
	}
	saturday := deps(w, time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC))
	saturday.Quotes = d.Quotes
	if err := appwatch.NewCheckQuotes(saturday).Execute(t.Context(), origin); err != nil || len(w.notes[tenant]) != 1 {
		t.Errorf("saturday: %v", err)
	}
}

// live keeps the quotes of Profit of each user.
type live map[uuid.UUID]map[string]realtime.Quote

func (l live) Latest(_ context.Context, user uuid.UUID, tickers []string) (map[string]realtime.Quote, error) {
	out := map[string]realtime.Quote{}
	for _, t := range tickers {
		if v, ok := l[user][t]; ok {
			out[t] = v
		}
	}
	return out, nil
}

func TestTheQuotesOfProfitPriceTheEntriesAndTheLevelsOfTheirUser(t *testing.T) {
	w := newWorld()
	tenant, ana, bia := uuid.New(), uuid.New(), uuid.New()
	now := time.Date(2026, 12, 22, 17, 20, 0, 0, time.UTC)
	fence := strategy.Scenario{Key: strategy.Key{Underlying: "PETR4", Structure: strategy.Fence}, Date: monday, Expiry: monday.AddDate(0, 1, 0),
		Legs: strategy.Position{
			{Side: strategy.Buy, Instrument: strategy.Stock, Ticker: "PETR4", Price: 30, Quantity: 1},
			{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "PETRA320", Strike: 32, Price: 1, Quantity: 1},
			{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "PETRM280", Strike: 28, Price: 0.5, Quantity: 1}},
		Idea: &strategy.Idea{Structure: strategy.Fence, ProbTheoretical: 0.5}}
	collar := fence
	collar.Key.Structure, collar.Legs = strategy.Collar, strategy.Position{{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "PETRM300", Price: 1, Quantity: 1}}
	w.ideas[monday] = []strategy.Scenario{fence, collar}
	w.bars["PETR4"] = []market.AssetBar{bar("PETR4", monday, 30, 31)}
	item := watch.Item{Ticker: "PETR4", BuyBelow: new(29.5), UpdatedAt: monday, Entries: []watch.Entry{
		{Structure: strategy.Fence, Target: 29, UpdatedAt: monday}, {Structure: strategy.Collar, Target: 5, UpdatedAt: monday}}}
	w.items[tenant] = map[uuid.UUID][]watch.Item{ana: {item}, bia: {item}}
	w.rules[tenant] = []alerts.Rule{{UserID: ana, RuleInput: alerts.RuleInput{Telegram: true, WatchLevels: true}}}
	share, legs := now.Add(-2*time.Minute), now.Add(-5*time.Minute)
	d := deps(w, now)
	d.Live = live{ana: {
		"PETR4":    {Ticker: "PETR4", Last: new(29.45), Bid: new(29.4), Ask: new(29.5), Open: new(30.0), High: new(30.1), Low: new(29.3), QuotedAt: share},
		"PETRA320": {Ticker: "PETRA320", Bid: new(1.2), Ask: new(1.3), QuotedAt: legs},
		"PETRM280": {Ticker: "PETRM280", Bid: new(0.5), Ask: new(0.6), QuotedAt: legs},
		// The collar has a stale quote only.
		"PETRM300": {Ticker: "PETRM300", Bid: new(0.1), Ask: new(0.1), QuotedAt: now.Add(-20 * time.Minute)},
	}}
	uc := appwatch.NewCheckLive(d)
	if err := uc.Execute(t.Context(), tenant, ana, origin); err != nil {
		t.Fatal(err)
	}
	notes := w.notes[tenant]
	if len(notes) != 2 {
		t.Fatalf("notes = %+v", notes)
	}
	entry, level := notes[0], notes[1]
	if entry.Kind == alerts.LevelReached {
		entry, level = level, entry
	}
	// The share and the put bought at the ask, the call sold at the bid:
	// 29.5 - 1.2 + 0.6 = 28.9, within the entry of 29.
	if entry.Kind != alerts.EntryReached || entry.Structure != "fence" || *entry.Cost != 28.9 || entry.Source != alerts.Profit ||
		!entry.QuotedAt.Equal(legs) || entry.UserID != ana || !entry.Date.Equal(tuesday) {
		t.Errorf("entry = %+v", entry)
	}
	if level.Kind != alerts.LevelReached || level.Mark != alerts.BuyBelow || *level.Price != 29.3 || level.Source != alerts.Profit ||
		!level.QuotedAt.Equal(share) || level.UserID != ana {
		t.Errorf("level = %+v", level)
	}
	types := map[string]int{}
	for _, e := range w.events {
		types[e.Type]++
	}
	if types[events.TypeNotificationCreated] != 2 || types["watch.quotes.checked"] != 1 {
		t.Errorf("events = %v", types)
	}
	// Once a day, nothing for a user without quotes, nothing without a session.
	if err := uc.Execute(t.Context(), tenant, ana, origin); err != nil || len(w.notes[tenant]) != 2 {
		t.Errorf("again: %v, %d", err, len(w.notes[tenant]))
	}
	if err := uc.Execute(t.Context(), tenant, bia, origin); err != nil || len(w.notes[tenant]) != 2 {
		t.Errorf("another user: %v, %d", err, len(w.notes[tenant]))
	}
	saturday := deps(w, time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC))
	saturday.Live = d.Live
	w.notes[tenant] = nil
	if err := appwatch.NewCheckLive(saturday).Execute(t.Context(), tenant, ana, origin); err != nil || len(w.notes[tenant]) != 0 {
		t.Errorf("saturday: %v", err)
	}
}

// breakoutSessions is a rally, a fall, a weaker rally, a shorter fall and a
// rise, whose 69th session breaks the line of the RSI highs before the price
// does. It returns the 68 sessions before tuesday and the bar of tuesday.
func breakoutSessions(ticker string) ([]market.AssetBar, chart.Bar) {
	var bars []chart.Bar
	price := 100.0
	for _, s := range []struct {
		n    int
		move float64
	}{{20, 0.2}, {12, 1.5}, {12, -1}, {8, 0.9}, {14, -0.5}, {3, 0.9}} {
		for range s.n {
			price += s.move
			bars = append(bars, chart.Bar{Open: price, High: price + 0.3, Low: price - 0.3, Close: price})
		}
	}
	day := tuesday
	for i := len(bars) - 1; i >= 0; i-- {
		bars[i].Date = day
		day = calendar.PreviousSession(day)
	}
	history := make([]market.AssetBar, len(bars)-1)
	for i, b := range bars[:len(bars)-1] {
		history[i] = market.AssetBar{Asset: market.Asset{Ticker: ticker}, Bar: b}
	}
	return history, bars[len(bars)-1]
}

func TestThePriceOfProfitPreviewsABreakoutOfTheRSIOfAWatchedShare(t *testing.T) {
	w := newWorld()
	tenant, ana := uuid.New(), uuid.New()
	now := time.Date(2026, 12, 22, 17, 20, 0, 0, time.UTC)
	history, today := breakoutSessions("VALE3")
	w.bars["VALE3"] = history
	w.items[tenant] = map[uuid.UUID][]watch.Item{ana: {{Ticker: "VALE3", UpdatedAt: monday}}}
	w.rules[tenant] = []alerts.Rule{{UserID: ana, RuleInput: alerts.RuleInput{Telegram: true, WatchSetups: true}}}
	at := now.Add(-time.Minute)
	d := deps(w, now)
	d.Live = live{ana: {"VALE3": {Ticker: "VALE3", Last: new(today.Close), Open: new(today.Open), High: new(today.High), Low: new(today.Low), QuotedAt: at}}}
	uc := appwatch.NewCheckLive(d)
	if err := uc.Execute(t.Context(), tenant, ana, origin); err != nil {
		t.Fatal(err)
	}
	notes := w.notes[tenant]
	if len(notes) != 1 {
		t.Fatalf("notes = %+v", notes)
	}
	n := notes[0]
	if n.Kind != alerts.Previewed || n.Setup != chart.RSIEarlyBreakout || n.Direction != chart.Bullish || !n.Date.Equal(tuesday) ||
		*n.Price != today.Close || n.Level == nil || *n.Level <= today.Close || n.Source != alerts.Profit || !n.QuotedAt.Equal(at) {
		t.Errorf("preview = %+v", n)
	}
	types := map[string]int{}
	for _, e := range w.events {
		types[e.Type]++
	}
	if types["chart.signal.previewed"] != 1 || types[events.TypeNotificationCreated] != 1 {
		t.Errorf("events = %v", types)
	}
	// Once a day; and not for a user who does not watch setups.
	if err := uc.Execute(t.Context(), tenant, ana, origin); err != nil || len(w.notes[tenant]) != 1 {
		t.Errorf("again: %v, %d", err, len(w.notes[tenant]))
	}
	w.notes[tenant] = nil
	w.rules[tenant] = []alerts.Rule{{UserID: ana, RuleInput: alerts.RuleInput{WatchLevels: true}}}
	if err := uc.Execute(t.Context(), tenant, ana, origin); err != nil || len(w.notes[tenant]) != 0 {
		t.Errorf("without setups: %v, %+v", err, w.notes[tenant])
	}
}
