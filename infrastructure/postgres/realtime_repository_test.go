package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestRealtimeBarsAreKeptPerUser(t *testing.T) {
	a := seedUser(t)
	user := uuid.MustParse(a.id)
	at := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	var r postgres.RealtimeRepository
	inTenantOf(t, a.tenant)(func(ctx context.Context) error {
		bars := []realtime.Bar{
			{Ticker: "PETR4", At: at, Open: 30, High: 30.5, Low: 29.9, Close: 30.2, Volume: 100},
			{Ticker: "PETR4", At: at.Add(5 * time.Minute), Open: 30.2, High: 30.3, Low: 30, Close: 30.1, Volume: 50},
			{Ticker: "VALE3", At: at, Open: 60, High: 60, Low: 60, Close: 60},
			{Ticker: "PETR4", At: at.Add(-31 * 24 * time.Hour), Open: 20, High: 20, Low: 20, Close: 20},
		}
		if err := r.Save(ctx, uuid.MustParse(a.tenant), user, bars, at); err != nil {
			return err
		}
		// The bar that is still forming comes again with new prices.
		bars[1].High, bars[1].Close = 30.6, 30.6
		if err := r.Save(ctx, uuid.MustParse(a.tenant), user, bars[1:2], at.Add(time.Minute)); err != nil {
			return err
		}
		got, err := r.Since(ctx, user, "PETR4", at.Add(-time.Hour), 10)
		if err != nil || len(got) != 2 || got[1].Close != 30.6 || !got[0].At.Equal(at) || got[0].Volume != 100 {
			return fmt.Errorf("Since() = %+v, %w", got, err)
		}
		if newest, _ := r.Since(ctx, user, "PETR4", at.Add(-time.Hour), 1); len(newest) != 1 || !newest[0].At.Equal(at.Add(5*time.Minute)) {
			t.Errorf("the newest of a limit = %+v", newest)
		}
		if err := r.Prune(ctx, user, at.Add(-30*24*time.Hour)); err != nil {
			return err
		}
		if old, _ := r.Since(ctx, user, "PETR4", time.Time{}, 10); len(old) != 2 {
			t.Errorf("after the prune = %+v", old)
		}
		if other, _ := r.Since(ctx, uuid.New(), "PETR4", time.Time{}, 10); len(other) != 0 {
			t.Errorf("bars of another user = %+v", other)
		}
		return nil
	})
}

func TestRealtimeBarsAreIsolated(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	a, b := seedUser(t), seedUser(t)
	for _, u := range []seededUser{a, b} {
		exec(t, owner, `INSERT INTO realtime_bars (tenant_id, user_id, ticker, at, open, high, low, close, volume, received_at)
			VALUES ($1, $2, 'PETR4', '2026-12-22 13:00:00+00', 30, 30, 30, 30, 1, now())`, u.tenant, u.id)
	}
	app := connectAs(t, pgtest.AppRole)
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		if n := count(t, tx, "SELECT count(*) FROM realtime_bars WHERE tenant_id IN ($1, $2)", a.tenant, b.tenant); n != 1 {
			t.Errorf("visible rows = %d, want only the tenant's own", n)
		}
		if n := exec(t, tx, "UPDATE realtime_bars SET volume = 2 WHERE tenant_id = $1", b.tenant); n != 0 {
			t.Errorf("rows of the other tenant changed = %d", n)
		}
		if n := exec(t, tx, "DELETE FROM realtime_bars WHERE tenant_id = $1", b.tenant); n != 0 {
			t.Errorf("rows of the other tenant deleted = %d", n)
		}
	})
	if n := count(t, app, "SELECT count(*) FROM realtime_bars"); n != 0 {
		t.Errorf("without a tenant = %d", n)
	}
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		_, err := tx.Exec(t.Context(), `INSERT INTO realtime_bars (tenant_id, user_id, ticker, at, open, high, low, close, volume, received_at)
			VALUES ($1, $2, 'VALE3', '2026-12-22 13:00:00+00', 30, 30, 30, 30, 1, now())`, b.tenant, b.id)
		assertCode(t, err, insufficientPrivilege)
	})
	// A bar must start on a multiple of five minutes.
	_, err := owner.Exec(t.Context(), `INSERT INTO realtime_bars (tenant_id, user_id, ticker, at, open, high, low, close, volume, received_at)
		VALUES ($1, $2, 'VALE3', '2026-12-22 13:01:00+00', 30, 30, 30, 30, 1, now())`, a.tenant, a.id)
	assertCode(t, err, "23514")
}

func TestTheQuotesJobFindsTheFollowedOptions(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	a := seedUser(t)
	exec(t, owner, `INSERT INTO assets (ticker, isin, name, class, kind) VALUES ('WTCH4', 'BRWTCH', 'WTCH', 'PN', 'stock') ON CONFLICT DO NOTHING`)
	exec(t, owner, `INSERT INTO strategy_scenarios (underlying, date, structure, regime, iv_bracket, season, expiry, legs, levels, prob_chart, prob_theoretical)
		VALUES ('WTCH4', '2099-01-02', 'fence', 'range', 'low', 'none', '2099-02-19', $1, '{"entry":40}', 0.5, 0.5)`,
		`[{"side":"buy","ticker":"WTCH4","instrument":"stock"},{"side":"sell","ticker":"WTCHB400","instrument":"call"},{"side":"buy","ticker":"x;DROP","instrument":"put"}]`)
	exec(t, owner, `INSERT INTO watch_items (tenant_id, user_id, ticker) VALUES ($1, $2, 'WTCH4')`, a.tenant, a.id)
	exec(t, owner, `INSERT INTO watch_entries (tenant_id, user_id, ticker, structure, target) VALUES ($1, $2, 'WTCH4', 'fence', 1)`, a.tenant, a.id)
	ingest := postgres.NewTransactor(openAs(t, pgtest.IngestRole))
	var got []string
	if err := ingest.WithTenant(t.Context(), settings.SystemTenant, func(ctx context.Context) (err error) {
		got, err = postgres.MarketRepository{}.WatchedOptions(ctx, 1000)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "WTCH4" || got[1] != "WTCHB400" {
		t.Errorf("WatchedOptions() = %v", got)
	}
	// The app role cannot list them.
	_, err := connectAs(t, pgtest.AppRole).Exec(t.Context(), "SELECT watched_option_tickers(10)")
	assertCode(t, err, insufficientPrivilege)
}
