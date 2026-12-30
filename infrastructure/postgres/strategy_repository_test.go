package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	appjournal "github.com/adirkuhn/b3core/application/journal"
	appmarket "github.com/adirkuhn/b3core/application/market"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
	"github.com/adirkuhn/b3core/internal/eventrecord"
)

func (u seededUser) identity() identity.Identity {
	return identity.Identity{UserID: uuid.MustParse(u.id), TenantID: uuid.MustParse(u.tenant)}
}

type fixedClock struct{ time.Time }

func (c fixedClock) Now() time.Time { return c.Time }

// fillMarket stores a steady uptrend with a full chain on every session. The
// volatility falls slowly, so options are cheap and spreads are bought.
func fillMarket(t *testing.T, sessions int) (dates []time.Time) {
	t.Helper()
	resetMarket(t)
	exec(t, pgtest.ConnectAsAdmin(t), "DELETE FROM system_configs")
	for d := calendar.Date(2026, 5, 4); len(dates) < sessions; d = calendar.NextSession(d) {
		dates = append(dates, d)
	}
	write := asSystem(t, pgtest.IngestRole)
	write(func(ctx context.Context) error {
		var r postgres.MarketRepository
		if err := r.SaveRates(ctx, []market.Rate{{Date: dates[0], Selic: 0.1365}}); err != nil {
			return err
		}
		for i, date := range dates {
			close, volatility := 40+float64(i)*0.1, 0.45-float64(i)*0.001
			day := market.Day{Date: date, Assets: []market.AssetBar{{Asset: market.Asset{Ticker: "ABCD4", ISIN: "X", Kind: market.Stock},
				Bar: chart.Bar{Open: close, High: close + 0.2, Low: close - 0.2, Close: close}}}}
			// A near expiry for most structures, and a far one for debit spreads.
			near := calendar.NextExpiry(date.AddDate(0, 0, 25))
			for expiry, prefixes := range map[time.Time][2]string{near: {"ABCDC", "ABCDP"}, calendar.NextExpiry(near.AddDate(0, 0, 25)): {"ABCDD", "ABCDQ"}} {
				years := float64(calendar.SessionsBetween(date, expiry)) / 252
				for strike := 30.0; strike <= 60; strike++ {
					for i, kind := range []pricing.Kind{pricing.Call, pricing.Put} {
						model := pricing.Option{Kind: kind, Spot: close, Strike: strike, Years: years, Rate: pricing.ContinuousRate(0.1365)}
						if price := model.Price(volatility); price > 0.01 {
							day.Options = append(day.Options, market.OptionQuote{Ticker: prefixes[i] + time.Duration(strike).String()[:2] + "0", UnderlyingISIN: "X",
								Expiry: expiry, Date: date, Kind: kind, Style: market.European, Strike: strike, Close: price, Trades: 9})
						}
					}
				}
			}
			day.Value(0.1365)
			if err := errors.Join(r.SaveDay(ctx, day), r.SaveRates(ctx, []market.Rate{{Date: date, Selic: 0.1365}})); err != nil {
				return err
			}
		}
		return nil
	})
	return dates
}

func TestFromScenariosToJournal(t *testing.T) {
	dates := fillMarket(t, 120)
	today := dates[len(dates)-1]
	clock := fixedClock{today.Add(20 * time.Hour)}
	var (
		prices      postgres.MarketRepository
		scenarios   postgres.ScenarioRepository
		suggestions postgres.SuggestionRepository
		trades      postgres.TradeRepository
		recorder    eventrecord.Recorder
		plain       = postgres.NewSettingsRepository(nil)
		ingest      = postgres.NewTransactor(openAs(t, pgtest.IngestRole))
		app         = postgres.NewTransactor(openAs(t, pgtest.AppRole))
		system      = events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
	)
	// The newest session comes first, so that a backfill does not delay its ideas.
	if err := ingest.WithTenant(t.Context(), settings.SystemTenant, func(ctx context.Context) error {
		got, err := scenarios.MissingSessions(ctx, 59, 2)
		if len(got) != 2 || !got[0].Equal(today) || !got[1].Equal(dates[59]) {
			t.Errorf("missing sessions = %v", got)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	update := appstrategy.NewUpdateScenarios(ingest, prices, scenarios, appstrategy.RuleSource{Settings: plain}, recorder, clock, nil)
	n, err := update.Execute(t.Context(), appmarket.ImportInput{Date: today, Origin: system})
	if err != nil || n < 61 {
		t.Fatalf("created and settled %d, %v", n, err)
	}
	if n, err := update.Execute(t.Context(), appmarket.ImportInput{Date: today, Origin: system}); n != 0 || err != nil {
		t.Errorf("again: %d, %v", n, err)
	}
	var created, won, settled int
	if err := pgtest.ConnectAsAdmin(t).QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE profit > 0), count(*) FILTER (WHERE settled)
		FROM strategy_scenarios WHERE structure LIKE 'bull%'`).Scan(&created, &won, &settled); err != nil {
		t.Fatal(err)
	}
	if created != 61 || settled < strategy.MinCases || won != settled {
		t.Errorf("a bull spread in a steady uptrend wins: created %d, won %d of %d", created, won, settled)
	}

	// The ideas of the latest session are kept whole, for everyone.
	browseIdeas := appstrategy.NewBrowseIdeas(postgres.NewTransactor(openAs(t, pgtest.AppRole)), scenarios)
	ideas, total, err := browseIdeas.Execute(t.Context(), strategy.IdeaFilter{Limit: 50})
	if err != nil || len(ideas) == 0 || total != len(ideas) {
		t.Fatalf("ideas = %d of %d, %v", len(ideas), total, err)
	}
	for i, s := range ideas {
		if !s.Date.Equal(today) || s.Idea == nil || s.Idea.ProbTheoretical <= 0 || len(s.Idea.Legs) == 0 ||
			i > 0 && (ideas[i-1].Structure == strategy.RateTrade && s.Structure != strategy.RateTrade ||
				ideas[i-1].Structure == s.Structure && s.Idea.ProbTheoretical > ideas[i-1].Idea.ProbTheoretical) {
			t.Errorf("idea %d = %+v", i, s)
		}
	}
	byChart, _, err := browseIdeas.Execute(t.Context(), strategy.IdeaFilter{Odds: strategy.ByChart, Limit: 50})
	if err != nil || len(byChart) != len(ideas) {
		t.Fatalf("by chart = %d, %v", len(byChart), err)
	}
	for i := 1; i < len(byChart); i++ {
		a, b := byChart[i-1], byChart[i]
		if a.Structure != strategy.RateTrade && b.Structure != strategy.RateTrade && b.Idea.ProbChart > a.Idea.ProbChart {
			t.Errorf("by chart: %d has %v after %v", i, b.Idea.ProbChart, a.Idea.ProbChart)
		}
	}
	one, total, err := browseIdeas.Execute(t.Context(), strategy.IdeaFilter{Structure: ideas[0].Structure, Underlying: "ABCD4", Limit: 1})
	if err != nil || len(one) != 1 || one[0].Structure != ideas[0].Structure || total < 1 {
		t.Errorf("filtered = %+v, %d, %v", one, total, err)
	}
	if none, total, err := browseIdeas.Execute(t.Context(), strategy.IdeaFilter{Underlying: "NONE3", Limit: 1}); err != nil || len(none) != 0 || total != 0 {
		t.Errorf("unknown asset = %+v, %d, %v", none, total, err)
	}
	// The watchlists read the best idea of each structure of a session.
	if err := app.WithTenant(t.Context(), settings.SystemTenant, func(ctx context.Context) error {
		got, err := scenarios.Ideas(ctx, today, []string{"ABCD4", "NONE3"})
		seen := map[strategy.Structure]bool{}
		for _, s := range got {
			if s.Underlying != "ABCD4" || !s.Date.Equal(today) || s.Idea == nil || seen[s.Structure] {
				t.Errorf("Ideas() has %+v", s)
			}
			seen[s.Structure] = true
		}
		if len(got) == 0 {
			t.Error("Ideas() is empty")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}

	ana, rui := seedUser(t), seedUser(t)
	analyse := appmarket.NewAnalyseAsset(app, prices, plain)
	suggest := appstrategy.NewSuggest(app, analyse, prices, suggestions, appstrategy.RuleSource{Settings: plain}, recorder, clock, nil)
	origin := events.Origin{ActorURI: identity.URI(ana.identity().UserID), CorrelationID: uuid.New()}
	found, err := suggest.Execute(t.Context(), appstrategy.SuggestInput{User: ana.identity(), Ticker: "ABCD4", Origin: origin})
	if err != nil || len(found) == 0 {
		t.Fatalf("suggestions = %+v, %v", found, err)
	}
	first := found[0]
	if first.Regime != chart.Uptrend || len(first.Legs) != 2 || first.Levels.StopLower == nil || first.History == nil || first.History.Rate() != 1 ||
		!first.Date.Equal(today) || first.ProbTheoretical <= 0 {
		t.Errorf("first = %+v, history = %+v", first, first.History)
	}
	// Each idea of the engine says what it wants from the price and whether the chart agrees, read back whole.
	for _, s := range found {
		if o := s.Outlook; o == nil || o.Aim == "" || o.Fit == "" || o.Reason == "" || o.Now == (o.Trigger != nil) && o.Fit == strategy.FitFor {
			t.Errorf("outlook of %s = %+v", s.Key.Structure, s.Outlook)
		} else if e := o.Evidence; e == nil || e.Regime != chart.Uptrend || e.Close <= 0 || e.Price != e.Close || len(e.Conditions) != 3 ||
			len(e.Checks) == 0 || e.Indicators.SMA20 == nil || e.Indicators.EMA9 == nil || e.Watch == nil || e.Watch.Confirm <= 0 || e.Watch.Stop == nil {
			t.Errorf("evidence of %s = %+v", s.Key.Structure, e)
		}
	}
	if o := first.Outlook; o != nil && (o.Aim != strategy.AimUp && o.Aim != strategy.AimFastUp || o.Fit != strategy.FitFor) {
		t.Errorf("a bull spread in an uptrend rides it: %+v", o)
	}
	var boi bool
	for _, s := range found {
		_, limited := s.Legs.MaxProfit()
		if s.Plan == nil || !s.Plan.ExitBy.Before(s.Expiry) || limited != (s.Returns != nil) || s.Returns != nil && s.Returns.Capital <= 0 {
			t.Errorf("%s: plan %+v, returns %+v", s.Key.Structure, s.Plan, s.Returns)
		}
		if s.Key.Structure == strategy.CallBackspread {
			boi = s.Plan.Danger != nil && *s.Plan.Danger == s.Legs[1].Strike && s.Legs[1].Quantity == 2 && s.Plan.ProfitAtTarget != nil
		}
		if s.Key.Structure == strategy.BullCallSpread && (s.Plan.MaxCost == nil || s.Plan.TakeProfit == nil) {
			t.Errorf("debit spread plan: %+v", s.Plan)
		}
	}
	if !boi {
		t.Error("a call backspread with its valley, two calls bought and its profit at the target, while options are cheap")
	}
	again, err := suggest.Execute(t.Context(), appstrategy.SuggestInput{User: ana.identity(), Ticker: "ABCD4", Origin: origin})
	if err != nil || !reflect.DeepEqual(again, found) {
		t.Errorf("a second request returns the same: %+v, %v", again, err)
	}

	// Strategies built by hand: any number a day, apart from the engine's.
	save := appstrategy.NewSave(app, analyse, prices, suggestions, appstrategy.RuleSource{Settings: plain}, recorder, clock)
	orders := make([]strategy.Order, len(first.Legs))
	for i, l := range first.Legs {
		orders[i] = strategy.Order{Side: l.Side, Ticker: l.Ticker, Quantity: 200 * (i + 1)}
	}
	var custom appstrategy.Saved
	for range 2 {
		saved, err := save.Execute(t.Context(), appstrategy.SaveInput{User: ana.identity(), Ticker: "ABCD4", Orders: orders, Origin: origin})
		if err != nil || saved.Units != 200 || saved.Suggestion.Key.Structure != strategy.Custom {
			t.Fatalf("saved = %+v, %v", saved, err)
		}
		mine, err := appstrategy.NewBrowse(app, suggestions).Find(t.Context(), ana.identity(), saved.Suggestion.ID)
		if err != nil || mine.Legs[1].Quantity != 2 || !reflect.DeepEqual(mine.Legs, saved.Suggestion.Legs) {
			t.Errorf("read back = %+v, %v", mine.Legs, err)
		}
		custom = saved
	}
	if err := app.WithTenant(t.Context(), ana.identity().TenantID, func(ctx context.Context) error {
		n, err := suggestions.CountCustom(ctx, ana.identity().UserID, "ABCD4", today)
		if n != 2 {
			t.Errorf("custom strategies = %d", n)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if again, err := suggest.Execute(t.Context(), appstrategy.SuggestInput{User: ana.identity(), Ticker: "ABCD4", Origin: origin}); err != nil || !reflect.DeepEqual(again, found) {
		t.Errorf("strategies built by hand are not the engine's: %d, %v", len(again), err)
	}

	browse := appstrategy.NewBrowse(app, suggestions)
	store := appjournal.Store{Transactor: app, Suggestions: suggestions, Trades: trades, Recorder: recorder, Clock: clock}
	open, closeTrade, diary := appjournal.NewOpenTrade(store), appjournal.NewCloseTrade(store), appjournal.NewBrowse(app, trades, prices)
	entry := journal.Entry{Quantity: 100, Price: 1.5, Day: today, Notes: "it's a ? test"}

	// Nobody else sees or changes it, not even a colleague of the same tenant.
	colleague := ana.identity()
	colleague.UserID = uuid.New()
	for name, other := range map[string]identity.Identity{"other tenant": rui.identity(), "colleague": colleague} {
		if _, err := browse.Find(t.Context(), other, first.ID); !errors.Is(err, strategy.ErrNotFound) {
			t.Errorf("%s reads it: %v", name, err)
		}
		if _, err := open.Execute(t.Context(), appjournal.OpenTradeInput{User: other, SuggestionID: first.ID, Entry: entry, Origin: origin}); !errors.Is(err, strategy.ErrNotFound) {
			t.Errorf("%s executes it: %v", name, err)
		}
		if err := appstrategy.NewIgnore(app, suggestions, recorder, clock).Execute(t.Context(), other, first.ID, origin); !errors.Is(err, strategy.ErrNotFound) {
			t.Errorf("%s ignores it: %v", name, err)
		}
	}

	trade, err := open.Execute(t.Context(), appjournal.OpenTradeInput{User: ana.identity(), SuggestionID: first.ID, Entry: entry, Origin: origin})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := open.Execute(t.Context(), appjournal.OpenTradeInput{User: ana.identity(), SuggestionID: first.ID, Entry: entry, Origin: origin}); !errors.Is(err, strategy.ErrNotOpen) {
		t.Errorf("executed twice: %v", err)
	}
	if _, err := diary.Find(t.Context(), rui.identity(), trade.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("other tenant reads the trade: %v", err)
	}
	stored, err := diary.Find(t.Context(), ana.identity(), trade.ID)
	if err != nil || stored.Notes != entry.Notes || stored.Underlying != "ABCD4" || stored.Structure != first.Key.Structure || stored.Exit != nil || !stored.OpenedOn.Equal(today) {
		t.Errorf("stored = %+v, %v", stored, err)
	}
	exit := journal.Exit{Price: 2, Day: today, Reason: journal.Target}
	if _, err := closeTrade.Execute(t.Context(), appjournal.CloseTradeInput{User: colleague, TradeID: trade.ID, Exit: exit, Origin: origin}); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("colleague closes the trade: %v", err)
	}
	if _, err := closeTrade.Execute(t.Context(), appjournal.CloseTradeInput{User: ana.identity(), TradeID: trade.ID, Exit: exit, Origin: origin}); err != nil {
		t.Fatal(err)
	}
	if _, err := closeTrade.Execute(t.Context(), appjournal.CloseTradeInput{User: ana.identity(), TradeID: trade.ID, Exit: exit, Origin: origin}); !errors.Is(err, journal.ErrClosed) {
		t.Errorf("closed twice: %v", err)
	}
	for _, tt := range []struct {
		closed *bool
		want   int
	}{{nil, 1}, {new(true), 1}, {new(false), 0}} {
		if got, err := diary.List(t.Context(), ana.identity(), journal.Filter{Closed: tt.closed, Limit: 9}); err != nil || len(got) != tt.want {
			t.Errorf("closed %v: %d trades, %v", tt.closed, len(got), err)
		}
	}
	summary, err := diary.Summary(t.Context(), ana.identity())
	want := journal.Summary{Executed: 1, Results: []journal.Result{{Structure: first.Key.Structure, Trades: 1, Wins: 1, Profit: 50}}}
	if err != nil || !reflect.DeepEqual(summary, want) {
		t.Errorf("summary = %+v, %v", summary, err)
	}

	// The closed trade of the user now counts, and only for this user.
	count := func(user identity.Identity) (cases int) {
		if err := app.WithTenant(t.Context(), user.TenantID, func(ctx context.Context) error {
			histories, err := suggestions.Histories(ctx, user.UserID, first.Key)
			cases = histories[2].Cases
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return cases
	}
	if a, r := count(ana.identity()), count(rui.identity()); a != r+1 || r < strategy.MinCases {
		t.Errorf("cases of Ana = %d, of Rui = %d", a, r)
	}
	open1, err := browse.List(t.Context(), ana.identity(), strategy.Filter{Status: strategy.Open, Limit: 9})
	all, err2 := browse.List(t.Context(), ana.identity(), strategy.Filter{Limit: 9})
	if err != nil || err2 != nil || len(all) != len(found)+2 || len(open1) != len(found)+1 {
		t.Errorf("open %d of %d, %v, %v", len(open1), len(all), err, err2)
	}

	// By chance, the highest first, a page after another without gaps.
	for _, odds := range []strategy.Odds{strategy.ByTheoretical, strategy.ByHistorical, strategy.ByChart} {
		first, err := browse.List(t.Context(), ana.identity(), strategy.Filter{Odds: odds, Limit: 2})
		rest, err2 := browse.List(t.Context(), ana.identity(), strategy.Filter{Odds: odds, Offset: 2, Limit: 99})
		if err != nil || err2 != nil {
			t.Fatal(err, err2)
		}
		paged := append(first, rest...)
		if want := strategy.SortByOdds(all, odds); len(paged) != len(want) {
			t.Fatalf("%s: %d of %d", odds, len(paged), len(want))
		} else {
			for i := range want {
				if paged[i].ID != want[i].ID {
					t.Errorf("%s: at %d got %v, want %v", odds, i, paged[i].ID, want[i].ID)
				}
			}
		}
	}
	if got := strategy.SortByOdds(found, strategy.ByTheoretical); got[0].ID != found[0].ID {
		t.Errorf("the ideas of an asset come by their theoretical chance")
	}

	// A strategy built by hand goes into the journal like a suggestion.
	cost := custom.Suggestion.Legs.Cost()
	handmade, err := open.Execute(t.Context(), appjournal.OpenTradeInput{User: ana.identity(), SuggestionID: custom.Suggestion.ID,
		Entry: journal.Entry{Quantity: int64(custom.Units), Price: cost, Day: today}, Origin: origin})
	if err != nil || handmade.Structure != strategy.Custom || handmade.Quantity != 200 {
		t.Errorf("custom trade = %+v, %v", handmade, err)
	}

	// A suggestion entered leg by leg, marked, corrected and closed leg by leg.
	idea := found[1]
	legs := make([]journal.LegEntry, len(idea.Legs))
	for i, l := range idea.Legs {
		price, _ := journal.PriceOf(l.Price)
		legs[i] = journal.LegEntry{Ticker: l.Ticker, Side: l.Side, Quantity: 100 * int64(l.Quantity), Price: price}
	}
	byLeg, err := open.Execute(t.Context(), appjournal.OpenTradeInput{User: ana.identity(), SuggestionID: idea.ID,
		Entry: journal.Entry{Quantity: 100, Day: today, Legs: legs}, Origin: origin})
	if err != nil {
		t.Fatal(err)
	}
	marked, err := diary.Find(t.Context(), ana.identity(), byLeg.ID)
	if err != nil || len(marked.Legs) != len(legs) || len(marked.Marks) == 0 || marked.Value(marked.Marks).Open == nil {
		t.Fatalf("marked = %+v, %v", marked, err)
	}
	if back := marked.Trade; !back.CreatedAt.Equal(byLeg.CreatedAt) {
		t.Errorf("created at %v, want %v", back.CreatedAt, byLeg.CreatedAt)
	} else if back.CreatedAt = byLeg.CreatedAt; !reflect.DeepEqual(back, byLeg) {
		t.Errorf("read back = %+v, want %+v", marked.Trade, byLeg)
	}
	adjustments := make([]journal.LegAdjustment, len(legs))
	for i, l := range legs {
		adjustments[i] = journal.LegAdjustment{Quantity: 2 * l.Quantity, Price: l.Price + 100}
	}
	adjust := appjournal.AdjustTradeInput{User: ana.identity(), TradeID: byLeg.ID, Origin: origin,
		Adjustment: journal.Adjustment{Quantity: 200, Day: today, Notes: "fills", Legs: adjustments}}
	for name, other := range map[string]identity.Identity{"other tenant": rui.identity(), "colleague": colleague} {
		wrong := adjust
		wrong.User = other
		if _, err := appjournal.NewAdjustTrade(store).Execute(t.Context(), wrong); !errors.Is(err, journal.ErrNotFound) {
			t.Errorf("%s adjusts the trade: %v", name, err)
		}
		if _, err := appjournal.NewCloseLeg(store).Execute(t.Context(), appjournal.CloseLegInput{User: other, TradeID: byLeg.ID, Position: 1,
			Exit: journal.LegExit{Day: today}, Reason: journal.Manual, Origin: origin}); !errors.Is(err, journal.ErrNotFound) {
			t.Errorf("%s closes a leg: %v", name, err)
		}
	}
	if _, err := appjournal.NewAdjustTrade(store).Execute(t.Context(), adjust); err != nil {
		t.Fatal(err)
	}
	for i := range legs {
		if _, err := appjournal.NewCloseLeg(store).Execute(t.Context(), appjournal.CloseLegInput{User: ana.identity(), TradeID: byLeg.ID, Position: i + 1,
			Exit: journal.LegExit{Price: 5000, Day: today}, Reason: journal.Target, Origin: origin}); err != nil {
			t.Fatal(err)
		}
	}
	closed, err := diary.Find(t.Context(), ana.identity(), byLeg.ID)
	if err != nil || closed.Exit == nil || closed.Exit.Reason != journal.Target || closed.Quantity != 200 || closed.Notes != "fills" || closed.Legs[0].Quantity != 2*legs[0].Quantity {
		t.Fatalf("closed = %+v, %v", closed, err)
	}
	if _, err := appjournal.NewReopenLeg(store).Execute(t.Context(), appjournal.ReopenLegInput{User: ana.identity(), TradeID: byLeg.ID, Position: 1, Origin: origin}); err != nil {
		t.Fatal(err)
	}
	if reopened, err := diary.Find(t.Context(), ana.identity(), byLeg.ID); err != nil || reopened.Exit != nil || reopened.Legs[0].Exit != nil || reopened.Legs[1].Exit == nil {
		t.Errorf("reopened = %+v, %v", reopened, err)
	}
}

func TestTradeLegsBelongToTheirTenant(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	a, b := seedUser(t), seedUser(t)
	exec(t, owner, `INSERT INTO assets (ticker, isin, name, class, kind) VALUES ('LEGS4', 'BRLEGS', 'LEGS', 'PN', 'stock') ON CONFLICT DO NOTHING`)
	legOf := func(u seededUser) (trade string) {
		suggestion := uuid.NewString()
		trade = uuid.NewString()
		exec(t, owner, `INSERT INTO suggestions (id, tenant_id, user_id, underlying, structure, regime, iv_bracket, season, date, expiry, legs, levels, prob_chart, prob_theoretical)
			VALUES ($1, $2, $3, 'LEGS4', 'bull_put_spread', 'range', 'low', 'none', '2026-12-18', '2027-01-15', '[]', '{"entry":40}', 0.5, 0.5)`,
			suggestion, u.tenant, u.id)
		exec(t, owner, `INSERT INTO trades (id, tenant_id, user_id, suggestion_id, quantity, entry_price, opened_on) VALUES ($1, $2, $3, $4, 1, 1, '2026-12-18')`,
			trade, u.tenant, u.id, suggestion)
		exec(t, owner, `INSERT INTO trade_legs (tenant_id, trade_id, position, side, instrument, ticker, strike, expiry, quantity, entry_price)
			VALUES ($1, $2, 1, 'buy', 'put', 'ABCDM280', 28, '2027-01-15', 100, 4500)`, u.tenant, trade)
		return trade
	}
	legOf(a)
	tradeB := legOf(b)
	app := connectAs(t, pgtest.AppRole)
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		if n := count(t, tx, "SELECT count(*) FROM trade_legs"); n != 1 {
			t.Errorf("visible legs = %d, want only the tenant's own", n)
		}
		if n := exec(t, tx, "UPDATE trade_legs SET quantity = 1 WHERE trade_id = $1", tradeB); n != 0 {
			t.Errorf("legs of the other tenant updated = %d", n)
		}
	})
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		_, err := tx.Exec(t.Context(), `INSERT INTO trade_legs (tenant_id, trade_id, position, side, instrument, ticker, expiry, quantity, entry_price)
			VALUES ($1, $2, 2, 'buy', 'put', 'ABCDM280', '2027-01-15', 1, 1)`, b.tenant, tradeB)
		assertCode(t, err, insufficientPrivilege)
	})
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		// The trade of the other tenant cannot get a leg in this one.
		_, err := tx.Exec(t.Context(), `INSERT INTO trade_legs (tenant_id, trade_id, position, side, instrument, ticker, expiry, quantity, entry_price)
			VALUES ($1, $2, 2, 'buy', 'put', 'ABCDM280', '2027-01-15', 1, 1)`, a.tenant, tradeB)
		assertCode(t, err, "23503")
	})
	if n := count(t, app, "SELECT count(*) FROM trade_legs"); n != 0 {
		t.Errorf("legs without a tenant = %d", n)
	}
}

func TestSplitMakesScenarioUnknown(t *testing.T) {
	dates := fillMarket(t, 85)
	owner := pgtest.ConnectAsAdmin(t)
	exec(t, owner, "UPDATE daily_bars SET open = open / 2, high = high / 2, low = low / 2, close = close / 2, distribution = 1 WHERE date >= $1", dates[70])
	update := appstrategy.NewUpdateScenarios(postgres.NewTransactor(openAs(t, pgtest.IngestRole)), postgres.MarketRepository{}, postgres.ScenarioRepository{},
		appstrategy.RuleSource{Settings: postgres.NewSettingsRepository(nil)}, eventrecord.Recorder{}, fixedClock{dates[84]}, nil)
	if _, err := update.Execute(t.Context(), appmarket.ImportInput{Date: dates[84], Origin: events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}}); err != nil {
		t.Fatal(err)
	}
	var settled, known int
	if err := owner.QueryRow(t.Context(), "SELECT count(*) FILTER (WHERE settled), count(profit) FROM strategy_scenarios WHERE date < $1 AND expiry >= $1", dates[70]).Scan(&settled, &known); err != nil {
		t.Fatal(err)
	}
	if known != 0 {
		t.Errorf("%d of %d settled scenarios have a profit across the split", known, settled)
	}
}

func TestBacktestFollowsTheIdeasOfAPastSession(t *testing.T) {
	dates := fillMarket(t, 120)
	app := postgres.NewTransactor(openAs(t, pgtest.AppRole))
	plain := postgres.NewSettingsRepository(nil)
	var prices postgres.MarketRepository
	clock := fixedClock{dates[len(dates)-1].Add(20 * time.Hour)}
	backtest := appstrategy.NewBacktest(app, appmarket.NewAnalyseAsset(app, prices, plain), prices, appstrategy.RuleSource{Settings: plain}, clock, nil)
	user := seedUser(t).identity()

	got, err := backtest.Execute(t.Context(), appstrategy.BacktestInput{User: user, Ticker: "ABCD4", Date: dates[70]})
	if err != nil || !got.Date.Equal(dates[70]) || len(got.Ideas) == 0 || got.Until != nil {
		t.Fatalf("backtest = %+v, %v", got, err)
	}
	for _, tested := range got.Ideas {
		run := tested.Run
		if len(run.Series) == 0 || !run.Series[0].Date.Equal(dates[70]) || run.Exit.Date.Before(dates[71]) || run.Exit.Reason == "" {
			t.Errorf("%s: run = %+v", tested.Idea.Structure, run.Exit)
		}
		// The share is the unadjusted close of the session that chose the strikes, and each leg has its price.
		if run.Entry != got.Spot || run.Exit.Spot <= 0 || len(run.Exit.Legs) != len(tested.Idea.Legs) {
			t.Errorf("%s: entry %v of %v, exit %+v", tested.Idea.Structure, run.Entry, got.Spot, run.Exit)
		}
	}
	if _, err := backtest.Execute(t.Context(), appstrategy.BacktestInput{User: user, Ticker: "ABCD4", Date: dates[len(dates)-1]}); !errors.Is(err, strategy.ErrNoLaterSessions) {
		t.Errorf("the last session: %v", err)
	}
}

func TestTradePlansAndOpenTrades(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	a, b := seedUser(t), seedUser(t)
	exec(t, owner, `INSERT INTO assets (ticker, isin, name, class, kind) VALUES ('PLAN4', 'BRPLAN', 'PLAN', 'PN', 'stock') ON CONFLICT DO NOTHING`)
	tradeOf := func(u seededUser, closed bool) string {
		structure := "itm_gut"
		if closed {
			structure = "covered_gut"
		}
		suggestion, trade := uuid.NewString(), uuid.NewString()
		exec(t, owner, `INSERT INTO suggestions (id, tenant_id, user_id, underlying, structure, regime, iv_bracket, season, date, expiry, legs, levels, prob_chart, prob_theoretical)
			VALUES ($1, $2, $3, 'PLAN4', $4, 'range', 'high', 'none', '2026-12-18', '2027-01-15', '[]', '{"entry":40}', 0.5, 0.5)`,
			suggestion, u.tenant, u.id, structure)
		exec(t, owner, `INSERT INTO trades (id, tenant_id, user_id, suggestion_id, quantity, entry_price, opened_on) VALUES ($1, $2, $3, $4, 1, -1, '2026-12-18')`,
			trade, u.tenant, u.id, suggestion)
		if closed {
			exec(t, owner, `UPDATE trades SET exit_price = 0, closed_on = '2026-12-21', exit_reason = 'manual' WHERE id = $1`, trade)
		}
		exec(t, owner, `INSERT INTO trade_legs (tenant_id, trade_id, position, side, instrument, ticker, strike, expiry, quantity, entry_price)
			VALUES ($1, $2, 1, 'sell', 'put', 'PLANM420', 42, '2027-01-15', 100, 25000)`, u.tenant, trade)
		return trade
	}
	open, closed := tradeOf(a, false), tradeOf(a, true)
	tradeOf(b, false)
	var r postgres.TradeRepository
	now := time.Date(2026, 12, 22, 21, 0, 0, 0, time.UTC)
	inTenantOf(t, a.tenant)(func(ctx context.Context) error {
		trade, err := r.Find(ctx, uuid.MustParse(a.id), uuid.MustParse(open))
		if err != nil || trade.Plan != nil {
			return fmt.Errorf("Find() = %+v, %w", trade, err)
		}
		if err := trade.SetPlan(journal.PlanInput{StopLoss: new(300.0), ManageAt: new(39.0)}, 40, now); err != nil {
			return err
		}
		if err := r.SavePlan(ctx, trade); err != nil {
			return err
		}
		back, err := r.Find(ctx, uuid.MustParse(a.id), trade.ID)
		if err != nil || back.Plan == nil || *back.Plan.StopLoss != 300 || *back.Plan.ManageFrom != 40 || back.Plan.TakeProfit != nil ||
			!back.Plan.UpdatedAt.Equal(now) {
			t.Errorf("plan read back = %+v, %v", back.Plan, err)
		}
		empty := back
		empty.Plan = nil
		if err := r.SavePlan(ctx, empty); err != nil {
			return err
		}
		if cleared, _ := r.Find(ctx, empty.UserID, empty.ID); cleared.Plan != nil {
			t.Errorf("removed plan read back = %+v", cleared.Plan)
		}
		if err := r.SavePlan(ctx, trade); err != nil {
			return err
		}
		gone, _ := r.Find(ctx, uuid.MustParse(a.id), uuid.MustParse(closed))
		gone.Plan = trade.Plan
		if err := r.SavePlan(ctx, gone); !errors.Is(err, journal.ErrClosed) {
			t.Errorf("plan of a closed trade: %v", err)
		}
		all, err := r.Open(ctx)
		if err != nil || len(all) != 1 || all[0].ID != trade.ID || len(all[0].Legs) != 1 || all[0].Plan == nil {
			t.Errorf("Open() = %+v, %v", all, err)
		}
		tenants, err := r.Tenants(ctx)
		if err != nil || !slices.Contains(tenants, uuid.MustParse(a.tenant)) || !slices.Contains(tenants, uuid.MustParse(b.tenant)) {
			t.Errorf("Tenants() = %v, %v", tenants, err)
		}

		// The notifications of the journal name the trade, and are told once.
		var notes postgres.AlertRepository
		roll := alerts.Notification{ID: uuid.New(), UserID: trade.UserID, Kind: alerts.RollDue, Ticker: "PLAN4", Date: now, Structure: "itm_gut",
			TradeID: trade.ID, Leg: "PLANM420", Quantity: 90, Price: new(1.0), Level: new(1.65), Expiry: new(trade.Legs[0].Expiry), CreatedAt: now}
		for i, want := range []bool{true, false} {
			again := roll
			again.ID = uuid.New()
			if added, err := notes.AddNotification(ctx, uuid.MustParse(a.tenant), again); err != nil || added != want {
				t.Errorf("add %d = %v, %v", i, added, err)
			}
		}
		for leg, want := range map[string]bool{"PLANM420": true, "": false, "OTHER": false} {
			if told, err := notes.Told(ctx, trade.ID, alerts.RollDue, leg, now.Add(-time.Hour)); err != nil || told != want {
				t.Errorf("told %q = %v, %v", leg, told, err)
			}
		}
		if told, _ := notes.Told(ctx, trade.ID, alerts.RollDue, "PLANM420", now.Add(time.Hour)); told {
			t.Error("told after a new plan")
		}
		listed, _, err := notes.Notifications(ctx, trade.UserID, 10)
		if err != nil || len(listed) != 1 || listed[0].TradeID != trade.ID || listed[0].Leg != "PLANM420" || listed[0].Quantity != 90 {
			t.Errorf("Notifications() = %+v, %v", listed, err)
		}
		return nil
	})
}

func TestAStrategyTurnedOffHasNoScenarios(t *testing.T) {
	dates := fillMarket(t, 85)
	owner := pgtest.ConnectAsAdmin(t)
	exec(t, owner, "DELETE FROM strategy_scenarios")
	exec(t, owner, "DELETE FROM strategy_configs")
	asSystem(t, pgtest.AdminRole)(func(ctx context.Context) error {
		return postgres.StrategyConfigRepository{}.Save(ctx, strategy.Config{Structure: strategy.BullCallSpread, Enabled: false})
	})
	update := appstrategy.NewUpdateScenarios(postgres.NewTransactor(openAs(t, pgtest.IngestRole)), postgres.MarketRepository{}, postgres.ScenarioRepository{},
		appstrategy.RuleSource{Settings: postgres.NewSettingsRepository(nil), Strategies: postgres.StrategyConfigRepository{}},
		eventrecord.Recorder{}, fixedClock{dates[84]}, nil)
	if _, err := update.Execute(t.Context(), appmarket.ImportInput{Date: dates[84], Origin: events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}}); err != nil {
		t.Fatal(err)
	}
	var off, others int
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE structure = 'bull_call_spread'), count(*) FILTER (WHERE structure <> 'bull_call_spread')
		FROM strategy_scenarios`).Scan(&off, &others); err != nil {
		t.Fatal(err)
	}
	if off != 0 || others == 0 {
		t.Errorf("bull call spreads %d, others %d", off, others)
	}
	exec(t, owner, "DELETE FROM strategy_configs")
}
