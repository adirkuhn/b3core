package postgres_test

import (
	"context"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestRealtimeQuotesKeepTheNewestAndTheLastOfEachMinute(t *testing.T) {
	a := seedUser(t)
	tenant, user := uuid.MustParse(a.tenant), uuid.MustParse(a.id)
	at := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	q := func(ticker string, at time.Time, bid float64) realtime.Quote {
		return realtime.Quote{Ticker: ticker, Bid: &bid, Ask: new(bid + 0.05), Last: new(bid), Trades: new(int64(7)), Volume: new(1e3),
			TradedAt: new(at.Add(-time.Hour)), QuotedAt: at}
	}
	var r postgres.RealtimeQuoteRepository
	inTenantOf(t, a.tenant)(func(ctx context.Context) error {
		if err := r.Save(ctx, tenant, user, []realtime.Quote{q("PETRA359", at, 7.6), {Ticker: "PETR4", QuotedAt: at}}, at); err != nil {
			return err
		}
		if err := r.Save(ctx, tenant, user, []realtime.Quote{q("PETRA359", at.Add(20*time.Second), 7.62)}, at); err != nil {
			return err
		}
		if err := r.Save(ctx, tenant, user, []realtime.Quote{q("PETRA359", at.Add(70*time.Second), 7.7)}, at); err != nil {
			return err
		}
		// A late push of an older quote changes neither the latest nor its
		// minute.
		if err := r.Save(ctx, tenant, user, []realtime.Quote{q("PETRA359", at.Add(10*time.Second), 7.5)}, at); err != nil {
			return err
		}
		latest, err := r.Latest(ctx, user, []string{"PETRA359", "PETR4", "VALE3"})
		if err != nil {
			return err
		}
		got := latest["PETRA359"]
		if len(latest) != 2 || got.Bid == nil || *got.Bid != 7.7 || !got.QuotedAt.Equal(at.Add(70*time.Second)) || *got.Trades != 7 ||
			!got.TradedAt.Equal(at.Add(70*time.Second-time.Hour)) {
			return fmt.Errorf("Latest() = %+v", latest)
		}
		if share := latest["PETR4"]; share.Last != nil || share.Bid != nil {
			t.Errorf("empty fields stay empty: %+v", share)
		}
		history, err := r.History(ctx, user, "PETRA359", at.Add(-time.Hour), 10)
		if err != nil {
			return err
		}
		if len(history) != 2 || *history[0].Bid != 7.62 || *history[1].Bid != 7.7 {
			return fmt.Errorf("History() = %+v", history)
		}
		if newest, _ := r.History(ctx, user, "PETRA359", at.Add(-time.Hour), 1); len(newest) != 1 || *newest[0].Bid != 7.7 {
			t.Errorf("the newest of a limit = %+v", newest)
		}
		if err := r.Prune(ctx, user, at.Add(time.Minute)); err != nil {
			return err
		}
		if history, _ := r.History(ctx, user, "PETRA359", time.Time{}, 10); len(history) != 1 {
			t.Errorf("after the prune = %+v", history)
		}
		if latest, _ := r.Latest(ctx, user, []string{"PETRA359", "PETR4"}); len(latest) != 1 {
			t.Errorf("latest after the prune = %+v", latest)
		}
		if other, _ := r.Latest(ctx, uuid.New(), []string{"PETRA359"}); len(other) != 0 {
			t.Errorf("quotes of another user = %+v", other)
		}
		return nil
	})
}

func TestRealtimeQuotesAreIsolated(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	a, b := seedUser(t), seedUser(t)
	for _, table := range []string{"realtime_quotes", "realtime_quote_minutes"} {
		minute := ""
		if table == "realtime_quote_minutes" {
			minute = ", minute"
		}
		insert := func(tenant, user, ticker string) string {
			values := "$1, $2, '" + ticker + "', 'profit', 7.7, '2026-12-22 13:00:10+00', now()"
			if minute != "" {
				values += ", '2026-12-22 13:00:00+00'"
			}
			return "INSERT INTO " + table + " (tenant_id, user_id, ticker, source, bid, quoted_at, received_at" + minute + ") VALUES (" + values + ")"
		}
		for _, u := range []seededUser{a, b} {
			exec(t, owner, insert(u.tenant, u.id, "PETRA359"), u.tenant, u.id)
		}
		app := connectAs(t, pgtest.AppRole)
		asTenant(t, app, a.tenant, func(tx pgx.Tx) {
			if n := count(t, tx, "SELECT count(*) FROM "+table+" WHERE tenant_id IN ($1, $2)", a.tenant, b.tenant); n != 1 {
				t.Errorf("%s: visible rows = %d, want only the tenant's own", table, n)
			}
			if n := exec(t, tx, "UPDATE "+table+" SET bid = 1 WHERE tenant_id = $1", b.tenant); n != 0 {
				t.Errorf("%s: rows of the other tenant changed = %d", table, n)
			}
			if n := exec(t, tx, "DELETE FROM "+table+" WHERE tenant_id = $1", b.tenant); n != 0 {
				t.Errorf("%s: rows of the other tenant deleted = %d", table, n)
			}
		})
		if n := count(t, app, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("%s: without a tenant = %d", table, n)
		}
		asTenant(t, app, a.tenant, func(tx pgx.Tx) {
			_, err := tx.Exec(t.Context(), insert(b.tenant, b.id, "VALE3"), b.tenant, b.id)
			assertCode(t, err, insufficientPrivilege)
		})
		// Only shares and options of B3, and no generic tickers.
		_, err := owner.Exec(t.Context(), insert(a.tenant, a.id, "BOVA"), a.tenant, a.id)
		assertCode(t, err, "23514")
	}
	// A minute is a whole minute.
	_, err := owner.Exec(t.Context(), `INSERT INTO realtime_quote_minutes (tenant_id, user_id, ticker, source, quoted_at, received_at, minute)
		VALUES ($1, $2, 'PETR4', 'profit', now(), now(), '2026-12-22 13:00:10+00')`, a.tenant, a.id)
	assertCode(t, err, "23514")
}

func TestTheMinutesKeepOnlyChangesAndTheUserCountsItsTickers(t *testing.T) {
	a := seedUser(t)
	tenant, user := uuid.MustParse(a.tenant), uuid.MustParse(a.id)
	at := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	var r postgres.RealtimeQuoteRepository
	inTenantOf(t, a.tenant)(func(ctx context.Context) error {
		q := realtime.Quote{Ticker: "PETRA359", Bid: new(7.6), Ask: new(7.65), QuotedAt: at}
		for i := range 3 { // sent again unchanged every five minutes
			q.QuotedAt = at.Add(time.Duration(i) * 5 * time.Minute)
			if err := r.Save(ctx, tenant, user, []realtime.Quote{q, {Ticker: "PETR4", Last: new(41.0), QuotedAt: q.QuotedAt}}, at); err != nil {
				return err
			}
		}
		q.QuotedAt, q.Bid = at.Add(20*time.Minute), new(7.7)
		if err := r.Save(ctx, tenant, user, []realtime.Quote{q}, at); err != nil {
			return err
		}
		history, err := r.History(ctx, user, "PETRA359", time.Time{}, 10)
		if err != nil {
			return err
		}
		if len(history) != 2 || *history[1].Bid != 7.7 {
			return fmt.Errorf("History() = %+v", history)
		}
		latest, _ := r.Latest(ctx, user, []string{"PETR4"})
		if !latest["PETR4"].QuotedAt.Equal(at.Add(10 * time.Minute)) {
			t.Errorf("the latest is still refreshed: %+v", latest)
		}
		if n, err := r.Count(ctx, user); err != nil || n != 2 {
			t.Errorf("Count() = %d, %v", n, err)
		}
		return nil
	})
}

func TestOnlyListedOptionsThatStillTradeCount(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	exec(t, owner, `INSERT INTO assets (ticker, isin, name, class, kind) VALUES ('LSTD4', 'BRLSTD', 'LSTD', 'PN', 'stock') ON CONFLICT DO NOTHING`)
	exec(t, owner, `INSERT INTO options (ticker, expiry, underlying, kind, style, first_date, last_date) VALUES
		('LSTDA10', '2099-01-16', 'LSTD4', 'call', 'american', '2098-01-01', '2098-12-30'),
		('LSTDA11', '2000-01-14', 'LSTD4', 'call', 'american', '1999-01-01', '2000-01-13')
		ON CONFLICT DO NOTHING`)
	a := seedUser(t)
	var got map[string]bool
	inTenantOf(t, a.tenant)(func(ctx context.Context) (err error) {
		got, err = postgres.MarketRepository{}.ListedOptions(ctx, []string{"LSTDA10", "LSTDA11", "LSTDA12"}, time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
		return err
	})
	if len(got) != 1 || !got["LSTDA10"] {
		t.Errorf("ListedOptions() = %v", got)
	}
}

func TestTheFamilyOfARootIsTheFreshQuotesOfTheUser(t *testing.T) {
	a := seedUser(t)
	tenant, user := uuid.MustParse(a.tenant), uuid.MustParse(a.id)
	at := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	var r postgres.RealtimeQuoteRepository
	inTenantOf(t, a.tenant)(func(ctx context.Context) error {
		push := []realtime.Quote{
			{Ticker: "PETRA359", Bid: new(7.7), QuotedAt: at},
			{Ticker: "PETR4", Last: new(41.0), QuotedAt: at},
			{Ticker: "PETRM48", Bid: new(0.1), QuotedAt: at.Add(-time.Hour)}, // stale
			{Ticker: "VALE3", Last: new(60.0), QuotedAt: at},                 // another root
		}
		if err := r.Save(ctx, tenant, user, push, at); err != nil {
			return err
		}
		got, err := r.Family(ctx, user, "PETR", at.Add(-realtime.Fresh), 10)
		if err != nil {
			return err
		}
		var tickers []string
		for _, q := range got {
			tickers = append(tickers, q.Ticker)
		}
		if !slices.Equal(tickers, []string{"PETR4", "PETRA359"}) || *got[1].Bid != 7.7 {
			t.Errorf("Family() = %v", tickers)
		}
		if got, _ := r.Family(ctx, user, "PETR", at.Add(-realtime.Fresh), 1); len(got) != 1 {
			t.Errorf("the limit holds: %d", len(got))
		}
		// Another user of the tenant reads none of them.
		if got, _ := r.Family(ctx, uuid.New(), "PETR", time.Time{}, 10); len(got) != 0 {
			t.Errorf("another user reads %d", len(got))
		}
		return nil
	})
}

func TestTheSpreadOfEachTickerOfARootIsMeasuredOverItsMinutes(t *testing.T) {
	a := seedUser(t)
	tenant, user := uuid.MustParse(a.tenant), uuid.MustParse(a.id)
	at := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	var r postgres.RealtimeQuoteRepository
	inTenantOf(t, a.tenant)(func(ctx context.Context) error {
		// Spreads of 2%, 4%, 6% and 8% of the mid, then a minute with one side.
		for i, ask := range []float64{1.02, 1.04, 1.06, 1.08} {
			q := realtime.Quote{Ticker: "PETRA41", Bid: new(1.0), Ask: new(ask), QuotedAt: at.Add(time.Duration(i) * time.Minute)}
			if err := r.Save(ctx, tenant, user, []realtime.Quote{q, {Ticker: "VALE3", Last: new(60.0 + float64(i)), QuotedAt: q.QuotedAt}}, at); err != nil {
				return err
			}
		}
		if err := r.Save(ctx, tenant, user, []realtime.Quote{{Ticker: "PETRA41", Bid: new(1.0), QuotedAt: at.Add(5 * time.Minute)}}, at); err != nil {
			return err
		}
		got, err := r.SpreadStats(ctx, user, "PETR", at.Add(-time.Hour), 10)
		if err != nil {
			return err
		}
		if len(got) != 1 || got[0].Ticker != "PETRA41" || got[0].Minutes != 5 || got[0].BothSides != 4 || got[0].Median == nil {
			return fmt.Errorf("SpreadStats() = %+v", got)
		}
		mid := func(ask float64) float64 { return (ask - 1) / ((ask + 1) / 2) }
		if want := (mid(1.04) + mid(1.06)) / 2; math.Abs(*got[0].Median-want) > 1e-9 {
			t.Errorf("median = %v, want %v", *got[0].Median, want)
		}
		if *got[0].P90 < mid(1.06) || *got[0].P90 > mid(1.08) {
			t.Errorf("p90 = %v", *got[0].P90)
		}
		if got, _ := r.SpreadStats(ctx, uuid.New(), "PETR", time.Time{}, 10); len(got) != 0 {
			t.Errorf("another user reads %d", len(got))
		}
		return nil
	})
}

func TestAQuoteKeepsHowLongItIsFresh(t *testing.T) {
	a := seedUser(t)
	tenant, user := uuid.MustParse(a.tenant), uuid.MustParse(a.id)
	at := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	var r postgres.RealtimeQuoteRepository
	inTenantOf(t, a.tenant)(func(ctx context.Context) error {
		quotes := []realtime.Quote{{Ticker: "PETRL394W5", Bid: new(1.2), QuotedAt: at, FreshFor: 20 * time.Minute}, {Ticker: "PETR4", Last: new(41.0), QuotedAt: at}}
		if err := r.Save(ctx, tenant, user, quotes, at); err != nil {
			return err
		}
		latest, err := r.Latest(ctx, user, []string{"PETRL394W5", "PETR4"})
		if err != nil {
			return err
		}
		if latest["PETRL394W5"].FreshFor != 20*time.Minute || latest["PETR4"].FreshFor != 0 {
			return fmt.Errorf("Latest() = %+v", latest)
		}
		family, err := r.Family(ctx, user, "PETR", at.Add(-time.Minute), 10)
		if err != nil {
			return err
		}
		if len(family) != 2 || family[1].FreshFor != 20*time.Minute {
			return fmt.Errorf("Family() = %+v", family)
		}
		return nil
	})
}

func TestTheFocusOfAUserLastsUntilItsTime(t *testing.T) {
	a := seedUser(t)
	tenant, user := uuid.MustParse(a.tenant), uuid.MustParse(a.id)
	now := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	var r postgres.RealtimeFocusRepository
	inTenantOf(t, a.tenant)(func(ctx context.Context) error {
		for i, ticker := range []string{"PETR4", "VALE3", "BOVA11"} {
			if err := r.Mark(ctx, tenant, user, ticker, now.Add(time.Duration(i+1)*time.Minute)); err != nil {
				return err
			}
		}
		// A new mark moves the time on.
		if err := r.Mark(ctx, tenant, user, "PETR4", now.Add(5*time.Minute)); err != nil {
			return err
		}
		got, err := r.Active(ctx, user, now.Add(90*time.Second))
		if err != nil {
			return err
		}
		want := []realtime.Focus{{Ticker: "VALE3", Until: now.Add(2 * time.Minute)}, {Ticker: "BOVA11", Until: now.Add(3 * time.Minute)},
			{Ticker: "PETR4", Until: now.Add(5 * time.Minute)}}
		if len(got) != len(want) {
			return fmt.Errorf("Active() = %+v, want %+v", got, want)
		}
		for i := range want {
			if got[i].Ticker != want[i].Ticker || !got[i].Until.Equal(want[i].Until) {
				return fmt.Errorf("Active() = %+v, want %+v", got, want)
			}
		}
		if err := r.Remove(ctx, user, []string{"VALE3"}, now.Add(90*time.Second)); err != nil {
			return err
		}
		if got, _ := r.Active(ctx, user, now); len(got) != 2 {
			t.Errorf("after Remove() = %+v", got)
		}
		if got, _ := r.Active(ctx, uuid.New(), now); len(got) != 0 {
			t.Errorf("another user = %+v", got)
		}
		return nil
	})
}

func TestTheFocusIsIsolated(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	a, b := seedUser(t), seedUser(t)
	insert := "INSERT INTO realtime_focus (tenant_id, user_id, ticker, until) VALUES ($1, $2, $3, now())"
	for _, u := range []seededUser{a, b} {
		exec(t, owner, insert, u.tenant, u.id, "PETR4")
	}
	app := connectAs(t, pgtest.AppRole)
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		if n := count(t, tx, "SELECT count(*) FROM realtime_focus WHERE tenant_id IN ($1, $2)", a.tenant, b.tenant); n != 1 {
			t.Errorf("visible rows = %d, want only the tenant's own", n)
		}
		if n := exec(t, tx, "UPDATE realtime_focus SET until = now() WHERE tenant_id = $1", b.tenant); n != 0 {
			t.Errorf("rows of the other tenant changed = %d", n)
		}
		if n := exec(t, tx, "DELETE FROM realtime_focus WHERE tenant_id = $1", b.tenant); n != 0 {
			t.Errorf("rows of the other tenant deleted = %d", n)
		}
	})
	if n := count(t, app, "SELECT count(*) FROM realtime_focus"); n != 0 {
		t.Errorf("without a tenant = %d", n)
	}
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		_, err := tx.Exec(t.Context(), insert, b.tenant, b.id, "VALE3")
		assertCode(t, err, insufficientPrivilege)
	})
	// Only shares are in focus.
	_, err := owner.Exec(t.Context(), insert, a.tenant, a.id, "PETRA359")
	assertCode(t, err, "23514")
}
