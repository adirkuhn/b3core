package realtime_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	apprealtime "github.com/adirkuhn/b3core/application/realtime"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
)

// board keeps the ports of the quotes in memory.
type board struct {
	desk
	saved    []realtime.Quote
	latest   map[string]realtime.Quote
	pruned   time.Time
	trades   []journal.Trade
	ideas    []strategy.Scenario
	ideasOn  time.Time
	expiries []time.Time
	chains   map[time.Time][]market.OptionQuote
	read     []time.Time
	listed   map[string]bool
	since    time.Time
	rateOn   time.Time
	spreads  []realtime.SpreadStat
	minutes  []realtime.Quote
	stored   int
}

func (b *board) ListedOptions(ctx context.Context, tickers []string, _ time.Time) (map[string]bool, error) {
	out := map[string]bool{}
	for _, t := range tickers {
		if b.listed == nil || b.listed[t] {
			out[t] = true
		}
	}
	return out, in(ctx)
}

type sink struct{ b *board }

func (s sink) Save(ctx context.Context, _, _ uuid.UUID, quotes []realtime.Quote, _ time.Time) error {
	s.b.saved = append(s.b.saved, quotes...)
	return in(ctx)
}

type quotes struct{ b *board }

func (q quotes) Latest(ctx context.Context, _ uuid.UUID, tickers []string) (map[string]realtime.Quote, error) {
	out := map[string]realtime.Quote{}
	for _, t := range tickers {
		if v, ok := q.b.latest[t]; ok {
			out[t] = v
		}
	}
	return out, in(ctx)
}

func (q quotes) History(ctx context.Context, _ uuid.UUID, ticker string, _ time.Time, limit int) ([]realtime.Quote, error) {
	if q.b.minutes != nil {
		return q.b.minutes[:min(len(q.b.minutes), limit)], in(ctx)
	}
	var out []realtime.Quote
	if v, ok := q.b.latest[ticker]; ok {
		out = append(out, v)
	}
	return out[:min(len(out), limit)], in(ctx)
}

// Family keeps the fake simple: the store is filtered as the database would.
func (q quotes) Family(ctx context.Context, _ uuid.UUID, root string, since time.Time, limit int) ([]realtime.Quote, error) {
	q.b.since = since
	var out []realtime.Quote
	for t, v := range q.b.latest {
		if strings.HasPrefix(t, root) && !v.QuotedAt.Before(since) {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b realtime.Quote) int { return strings.Compare(a.Ticker, b.Ticker) })
	return out[:min(len(out), limit)], in(ctx)
}

func (q quotes) SpreadStats(ctx context.Context, _ uuid.UUID, root string, from time.Time, limit int) ([]realtime.SpreadStat, error) {
	q.b.since = from
	var out []realtime.SpreadStat
	for _, s := range q.b.spreads {
		if strings.HasPrefix(s.Ticker, root) {
			out = append(out, s)
		}
	}
	return out[:min(len(out), limit)], in(ctx)
}

func (q quotes) Count(ctx context.Context, _ uuid.UUID) (int, error) { return q.b.stored, in(ctx) }

func (q quotes) Prune(ctx context.Context, _ uuid.UUID, before time.Time) error {
	q.b.pruned = before
	return in(ctx)
}

func (b *board) List(ctx context.Context, _ uuid.UUID, f journal.Filter) ([]journal.Trade, error) {
	if f.Closed == nil || *f.Closed || f.Limit <= 0 {
		return nil, errors.New("open trades only, bounded")
	}
	return b.trades, in(ctx)
}

func (b *board) Ideas(ctx context.Context, date time.Time, _ []string) ([]strategy.Scenario, error) {
	b.ideasOn = date
	return b.ideas, in(ctx)
}

func (b *board) Expiries(ctx context.Context, _ string) ([]time.Time, error) {
	return b.expiries, in(ctx)
}

func (b *board) Chain(ctx context.Context, _ string, expiry time.Time) ([]market.OptionQuote, error) {
	b.read = append(b.read, expiry)
	return b.chains[expiry], in(ctx)
}

type watched struct{ items []watch.Item }

func (w watched) List(ctx context.Context, _ uuid.UUID) ([]watch.Item, error) {
	return w.items, in(ctx)
}

func quoteDeps(b *board) apprealtime.Deps {
	return apprealtime.Deps{Transactor: b, Watchlist: watched{b.items}, Settings: settingsOf{&b.desk}, Recorder: b, Clock: clock{},
		Sink: sink{b}, Quotes: quotes{b}, Trades: b, Ideas: b, Chains: b, Listed: b, Rates: b}
}

func openTrade(legs ...journal.Leg) journal.Trade { return journal.Trade{ID: uuid.New(), Legs: legs} }

var user = identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}

func TestAPushOfQuotesKeepsWhatTheUserFollows(t *testing.T) {
	b := &board{}
	b.items = []watch.Item{{Ticker: "PETR4"}}
	b.trades = []journal.Trade{openTrade(journal.Leg{Ticker: "VALEA60", Instrument: strategy.Call})}
	key := uuid.New()
	at := now.Add(-time.Minute)
	push := []realtime.Quote{
		{Ticker: "PETR4", Last: new(41.14), QuotedAt: at},
		{Ticker: "PETRA359", Bid: new(7.66), Ask: new(7.71), QuotedAt: now},
		{Ticker: "VALEA60", Bid: new(1.0), QuotedAt: at},
		{Ticker: "ITUB4", Last: new(30.0), QuotedAt: at},
		{Ticker: "ITUBA30", Last: new(1.0), QuotedAt: at},
	}
	got, err := apprealtime.NewPushQuotes(quoteDeps(b)).Execute(t.Context(),
		apprealtime.PushQuotesInput{User: user, KeyID: key, Quotes: push, Origin: origin})
	if err != nil {
		t.Fatal(err)
	}
	if got.Kept != 3 || got.Ignored != 2 || len(b.saved) != 3 || b.saved[1].Ticker != "PETRA359" || b.saved[2].Ticker != "VALEA60" {
		t.Errorf("Execute() = %+v, saved %+v", got, b.saved)
	}
	if want := now.Add(-30 * 24 * time.Hour); !b.pruned.Equal(want) {
		t.Errorf("pruned before %v, want %v", b.pruned, want)
	}
	if len(b.events) != 1 || b.events[0].Type != events.TypeRealtimeQuotesReceived || b.events[0].TenantID != user.TenantID {
		t.Fatalf("events = %+v", b.events)
	}
	if p := b.events[0].Payload.(events.RealtimeQuotesPayload); p.Quotes != 3 || p.Ignored != 2 || p.KeyID != key ||
		p.Source != realtime.Profit || p.Latest != now.UTC().Format(time.RFC3339) {
		t.Errorf("payload = %+v", p)
	}
}

func TestAnInvalidPushOfQuotesStoresNothing(t *testing.T) {
	b := &board{}
	_, err := apprealtime.NewPushQuotes(quoteDeps(b)).Execute(t.Context(),
		apprealtime.PushQuotesInput{User: user, Quotes: []realtime.Quote{{Ticker: "PETR4", QuotedAt: now.Add(-time.Hour)}}, Origin: origin})
	if !errors.Is(err, realtime.ErrInvalid) || len(b.saved) != 0 || len(b.events) != 0 {
		t.Errorf("err = %v, saved %d, events %d", err, len(b.saved), len(b.events))
	}
}

func TestTheCollectorFollowsTheLegsOfTheEntriesTheTradesAndTheChain(t *testing.T) {
	week, jan, feb, mar := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC),
		time.Date(2027, 2, 19, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 19, 0, 0, 0, 0, time.UTC)
	call := func(ticker string, strike float64) market.OptionQuote {
		return market.OptionQuote{Ticker: ticker, Kind: pricing.Call, Strike: strike, Spot: 41}
	}
	b := &board{
		expiries: []time.Time{week, jan, feb, mar},
		chains: map[time.Time][]market.OptionQuote{
			week: {call("PETRL41W5", 41)},
			jan:  {call("PETRA40", 40), call("PETRA42", 42)},
			feb:  {call("PETRB41", 41)},
			mar:  {call("PETRC41", 41)},
		},
	}
	b.items = []watch.Item{{Ticker: "VALE3"}, {Ticker: "PETR4", Entries: []watch.Entry{{Structure: strategy.Fence}}}}
	b.ideas = []strategy.Scenario{
		{Underlying: "PETR4", Structure: strategy.Fence, Legs: strategy.Position{
			{Ticker: "PETR4", Instrument: strategy.Stock}, {Ticker: "PETRA400", Instrument: strategy.Call}}},
		{Underlying: "PETR4", Structure: strategy.ShortStraddle, Legs: strategy.Position{{Ticker: "PETRM300", Instrument: strategy.Put}}},
	}
	closed := journal.LegExit{Price: 1}
	b.trades = []journal.Trade{openTrade(journal.Leg{Ticker: "VALEA60", Instrument: strategy.Call},
		journal.Leg{Ticker: "VALEB70", Instrument: strategy.Call, Exit: &closed})}
	follow := apprealtime.NewFollow(quoteDeps(b))
	got, err := follow.Execute(t.Context(), user, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Shares, []string{"PETR4", "VALE3"}) || !slices.Equal(got.Options, []string{"PETRA400", "VALEA60"}) {
		t.Errorf("without the chain = %+v", got)
	}
	if want := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC); !b.ideasOn.Equal(want) {
		t.Errorf("ideas of %v, want the last session", b.ideasOn)
	}
	got, err = follow.Execute(t.Context(), user, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"PETRA40", "PETRA400", "PETRA42", "PETRB41", "VALEA60"}; !slices.Equal(got.Options, want) {
		t.Errorf("with the chain = %v, want %v", got.Options, want)
	}
	for _, e := range b.read {
		if e.Equal(mar) {
			t.Error("the chain stops at the second monthly expiry")
		}
	}
}

func TestTheLatestQuotesOfAUserAreRead(t *testing.T) {
	b := &board{latest: map[string]realtime.Quote{"PETR4": {Ticker: "PETR4", Last: new(41.14), QuotedAt: now}}}
	got, err := apprealtime.NewReadQuotes(quoteDeps(b)).Latest(t.Context(), user, []string{"PETR4", "VALE3"})
	if err != nil || len(got) != 1 || got[0].Ticker != "PETR4" {
		t.Errorf("Latest() = %+v, %v", got, err)
	}
	history, err := apprealtime.NewReadQuotes(quoteDeps(b)).History(t.Context(), user, "PETR4")
	if err != nil || len(history) != 1 {
		t.Errorf("History() = %+v, %v", history, err)
	}
}

func TestAPushKeepsOnlyListedOptionsAndAThousandTickersAUser(t *testing.T) {
	b := &board{listed: map[string]bool{"PETRA359": true, "PETRA360": true}, stored: realtime.MaxTickers - 1,
		latest: map[string]realtime.Quote{"PETRA360": {Ticker: "PETRA360"}}}
	b.items = []watch.Item{{Ticker: "PETR4"}}
	push := []realtime.Quote{
		{Ticker: "PETRA1", Bid: new(1.0), QuotedAt: now},   // no such option
		{Ticker: "PETRA359", Bid: new(1.0), QuotedAt: now}, // new, the last room
		{Ticker: "PETRA360", Bid: new(1.0), QuotedAt: now}, // stored already
		{Ticker: "PETR4", Last: new(41.0), QuotedAt: now},  // new, no room left
	}
	got, err := apprealtime.NewPushQuotes(quoteDeps(b)).Execute(t.Context(), apprealtime.PushQuotesInput{User: user, Quotes: push, Origin: origin})
	if err != nil {
		t.Fatal(err)
	}
	var saved []string
	for _, q := range b.saved {
		saved = append(saved, q.Ticker)
	}
	if got.Kept != 2 || got.Ignored != 2 || !slices.Equal(saved, []string{"PETRA359", "PETRA360"}) {
		t.Errorf("Execute() = %+v, saved %v", got, saved)
	}
}

func TestTheFamilyOfAShareIsItAndItsOptionsQuotedLately(t *testing.T) {
	fresh, stale := now.Add(-time.Minute), now.Add(-realtime.Fresh-time.Second)
	b := &board{latest: map[string]realtime.Quote{
		"PETR4":    {Ticker: "PETR4", Last: new(41.0), QuotedAt: fresh},
		"PETR3":    {Ticker: "PETR3", Last: new(44.0), QuotedAt: fresh}, // another share of the root
		"PETRA359": {Ticker: "PETRA359", Bid: new(7.7), QuotedAt: fresh},
		"PETRM48":  {Ticker: "PETRM48", Bid: new(0.1), QuotedAt: stale},
		"VALE3":    {Ticker: "VALE3", Last: new(60.0), QuotedAt: fresh},
	}}
	got, err := apprealtime.NewReadQuotes(quoteDeps(b)).Underlying(t.Context(), user, "PETR4")
	if err != nil {
		t.Fatal(err)
	}
	var tickers []string
	for _, q := range got {
		tickers = append(tickers, q.Ticker)
	}
	if !slices.Equal(tickers, []string{"PETR4", "PETRA359"}) || !b.since.Equal(now.Add(-realtime.Fresh)) {
		t.Errorf("Underlying() = %v since %v", tickers, b.since)
	}
	if _, err := apprealtime.NewReadQuotes(quoteDeps(b)).Underlying(t.Context(), user, "PETRA359"); !errors.Is(err, realtime.ErrInvalid) {
		t.Errorf("an option is no underlying: %v", err)
	}
}

func TestTheStatsOfAShareAreItsIntradayVolatilityAndTheSpreadsOfItsOptions(t *testing.T) {
	median := 0.04
	b := &board{spreads: []realtime.SpreadStat{{Ticker: "PETRA41", Minutes: 300, BothSides: 280, Median: &median}}}
	for i := range 41 {
		b.minutes = append(b.minutes, realtime.Quote{Ticker: "PETR4", Last: new(40 + 0.01*float64(i%2)), QuotedAt: now.Add(time.Duration(i-60) * time.Minute)})
	}
	got, err := apprealtime.NewReadQuotes(quoteDeps(b)).Stats(t.Context(), user, "PETR4")
	if err != nil {
		t.Fatal(err)
	}
	if got.Volatility == nil || *got.Volatility <= 0 || got.Minutes != 41 || len(got.Spreads) != 1 || !b.since.Equal(now.Add(-realtime.Window)) {
		t.Errorf("Stats() = %+v since %v", got, b.since)
	}
	if _, err := apprealtime.NewReadQuotes(quoteDeps(b)).Stats(t.Context(), user, "PETRA41"); !errors.Is(err, realtime.ErrInvalid) {
		t.Errorf("an option: %v", err)
	}
}
