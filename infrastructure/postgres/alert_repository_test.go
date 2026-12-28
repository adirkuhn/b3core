package postgres_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func inTenantOf(t *testing.T, tenant string) func(func(context.Context) error) {
	t.Helper()
	transactor := postgres.NewTransactor(openAs(t, pgtest.AppRole))
	return func(fn func(context.Context) error) {
		t.Helper()
		if err := transactor.WithTenant(t.Context(), uuid.MustParse(tenant), fn); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAlertRepositoryKeepsRulesAndNotifications(t *testing.T) {
	a, b := seedUser(t), seedUser(t)
	var r postgres.AlertRepository
	ana, bia := uuid.MustParse(a.id), uuid.MustParse(b.id)
	inA, inB := inTenantOf(t, a.tenant), inTenantOf(t, b.tenant)
	tenantA, tenantB := uuid.MustParse(a.tenant), uuid.MustParse(b.tenant)

	inA(func(ctx context.Context) error {
		if _, err := r.Rule(ctx, ana); !errors.Is(err, alerts.ErrNoRule) {
			t.Errorf("Rule() before = %v", err)
		}
		rule := alerts.Rule{UserID: ana, RuleInput: alerts.RuleInput{Bullish: true, Tickers: []string{"PETR4"}, Telegram: true}, UpdatedAt: time.Now()}
		if err := r.SaveRule(ctx, tenantA, rule); err != nil {
			return err
		}
		rule.Bearish, rule.OnConfirm = true, true
		return r.SaveRule(ctx, tenantA, rule)
	})
	inB(func(ctx context.Context) error {
		return r.SaveRule(ctx, tenantB, alerts.Rule{UserID: bia, RuleInput: alerts.RuleInput{Bearish: true}, UpdatedAt: time.Now()})
	})
	inA(func(ctx context.Context) error {
		got, err := r.Rule(ctx, ana)
		if err != nil || !got.Bullish || !got.Bearish || !got.OnConfirm || !got.Telegram || !slices.Equal(got.Tickers, []string{"PETR4"}) {
			t.Errorf("Rule() = %+v, %v", got, err)
		}
		rules, err := r.Rules(ctx)
		if len(rules) != 1 || rules[0].UserID != ana {
			t.Errorf("Rules() = %+v", rules)
		}
		return err
	})

	// The tenants are found across RLS, from the system tenant.
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) error {
		for name, tc := range map[string]struct {
			ticker    string
			direction chart.Direction
			kind      chart.SignalKind
			want      []uuid.UUID
		}{
			"bullish PETR4": {"PETR4", chart.Bullish, chart.SignalDetected, []uuid.UUID{tenantA}},
			"bullish VALE3": {"VALE3", chart.Bullish, chart.SignalDetected, nil},
			"bearish VALE3": {"VALE3", chart.Bearish, chart.SignalDetected, []uuid.UUID{tenantB}},
			"confirmed":     {"PETR4", chart.Bearish, chart.SignalConfirmed, []uuid.UUID{tenantA}},
		} {
			got, err := r.Tenants(ctx, tc.ticker, tc.direction, tc.kind)
			if err != nil {
				return err
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s: Tenants() = %v, want %v", name, got, tc.want)
			}
		}
		return nil
	})

	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	note := alerts.Notification{ID: uuid.New(), UserID: ana, Kind: alerts.Detected, Ticker: "PETR4", Setup: chart.RSIEarlyBreakout,
		Direction: chart.Bullish, Date: day, Level: new(38.5), CreatedAt: time.Now()}
	inA(func(ctx context.Context) error {
		added, err := r.AddNotification(ctx, tenantA, note)
		if err != nil || !added {
			t.Fatalf("AddNotification() = %v, %v", added, err)
		}
		again := note
		again.ID = uuid.New()
		if added, err := r.AddNotification(ctx, tenantA, again); err != nil || added {
			t.Errorf("again = %v, %v", added, err)
		}
		confirmed := note
		confirmed.ID, confirmed.Kind, confirmed.ConfirmedOn, confirmed.CreatedAt = uuid.New(), alerts.Confirmed, new(day.AddDate(0, 0, 1)), time.Now().Add(time.Second)
		if _, err := r.AddNotification(ctx, tenantA, confirmed); err != nil {
			return err
		}
		got, unread, err := r.Notifications(ctx, ana, 10)
		if err != nil || unread != 2 || len(got) != 2 || got[0].Kind != alerts.Confirmed || got[0].ConfirmedOn == nil ||
			*got[1].Level != 38.5 || got[1].Setup != chart.RSIEarlyBreakout || !got[1].Date.Equal(day) {
			t.Errorf("Notifications() = %+v, %d, %v", got, unread, err)
		}
		found, err := r.Notification(ctx, note.ID)
		if err != nil || found.Ticker != "PETR4" {
			t.Errorf("Notification() = %+v, %v", found, err)
		}
		if n, err := r.MarkRead(ctx, ana, time.Now()); err != nil || n != 2 {
			t.Errorf("MarkRead() = %d, %v", n, err)
		}
		if _, unread, _ := r.Notifications(ctx, ana, 10); unread != 0 {
			t.Errorf("unread = %d", unread)
		}
		return nil
	})
	inB(func(ctx context.Context) error {
		if _, err := r.Notification(ctx, note.ID); !errors.Is(err, alerts.ErrNotFound) {
			t.Errorf("tenant B sees the notification of A: %v", err)
		}
		return nil
	})
	inA(func(ctx context.Context) error {
		removed, err := r.RemoveRule(ctx, ana)
		if !removed {
			t.Error("not removed")
		}
		return err
	})
}

func TestChatsAreLinkedByCode(t *testing.T) {
	a := seedUser(t)
	var r postgres.AlertRepository
	owner := alerts.Tenancy{TenantID: uuid.MustParse(a.tenant), UserID: uuid.MustParse(a.id)}
	inA := inTenantOf(t, a.tenant)
	_, hash, _ := alerts.NewCode()
	_, expired, _ := alerts.NewCode()
	_, older, _ := alerts.NewCode()
	inA(func(ctx context.Context) error {
		if _, err := r.Chat(ctx, owner.UserID); !errors.Is(err, alerts.ErrNotLinked) {
			t.Errorf("Chat() before = %v", err)
		}
		if err := r.SaveCode(ctx, owner, expired, time.Now().Add(-time.Minute)); err != nil {
			return err
		}
		if err := r.SaveCode(ctx, owner, older, time.Now().Add(time.Minute)); err != nil {
			return err
		}
		return r.SaveCode(ctx, owner, hash, time.Now().Add(time.Minute))
	})
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) error {
		got, ok, err := r.CodeOwner(ctx, hash)
		if err != nil || !ok || got != owner {
			t.Errorf("CodeOwner() = %+v, %v, %v", got, ok, err)
		}
		if _, ok, _ := r.CodeOwner(ctx, expired); ok {
			t.Error("an expired code has an owner")
		}
		// A user holds one code at a time: asking again cannot fill the table.
		if _, ok, _ := r.CodeOwner(ctx, older); ok {
			t.Error("an older code still has an owner")
		}
		return err
	})
	inA(func(ctx context.Context) error {
		if err := r.Link(ctx, owner, 4242); err != nil {
			return err
		}
		// Linking again replaces the chat.
		if err := r.Link(ctx, owner, 4343); err != nil {
			return err
		}
		chat, err := r.Chat(ctx, owner.UserID)
		if chat != 4343 {
			t.Errorf("Chat() = %d", chat)
		}
		return err
	})
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) error {
		if _, ok, _ := r.CodeOwner(ctx, hash); ok {
			t.Error("a used code still has an owner")
		}
		return nil
	})
	inA(func(ctx context.Context) error {
		removed, err := r.Unlink(ctx, owner.UserID)
		if !removed {
			t.Error("not unlinked")
		}
		return err
	})
}

func TestAlertTablesAreIsolated(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	a, b := seedUser(t), seedUser(t)
	for _, u := range []seededUser{a, b} {
		exec(t, owner, `INSERT INTO alert_rules (tenant_id, user_id, bullish, bearish, on_confirm, telegram) VALUES ($1, $2, true, false, false, false)`, u.tenant, u.id)
		exec(t, owner, `INSERT INTO notifications (id, tenant_id, user_id, kind, ticker, setup, direction, date, level)
			VALUES (gen_random_uuid(), $1, $2, 'detected', 'PETR4', 'rsi_early_breakout', 'bullish', '2026-12-23', 38.5)`, u.tenant, u.id)
		exec(t, owner, `INSERT INTO telegram_links (tenant_id, user_id, chat_id) VALUES ($1, $2, 1)`, u.tenant, u.id)
		exec(t, owner, `INSERT INTO telegram_codes (code_hash, tenant_id, user_id, expires_at) VALUES (sha256(gen_random_uuid()::text::bytea), $1, $2, now() + interval '1 minute')`, u.tenant, u.id)
	}
	app := connectAs(t, pgtest.AppRole)
	for _, table := range []string{"alert_rules", "notifications", "telegram_links", "telegram_codes"} {
		asTenant(t, app, a.tenant, func(tx pgx.Tx) {
			if n := count(t, tx, "SELECT count(*) FROM "+table+" WHERE tenant_id IN ($1, $2)", a.tenant, b.tenant); n != 1 {
				t.Errorf("%s: visible rows = %d, want only the tenant's own", table, n)
			}
			column := "tenant_id"
			if table == "notifications" {
				column = "read_at"
			}
			if table == "telegram_codes" {
				if n := exec(t, tx, "DELETE FROM telegram_codes WHERE tenant_id = $1", b.tenant); n != 0 {
					t.Errorf("codes of the other tenant deleted = %d", n)
				}
				return
			}
			if n := exec(t, tx, "UPDATE "+table+" SET "+column+" = "+column+" WHERE tenant_id = $1", b.tenant); n != 0 {
				t.Errorf("%s: rows of the other tenant changed = %d", table, n)
			}
		})
		if n := count(t, app, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("%s without a tenant = %d", table, n)
		}
	}
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		_, err := tx.Exec(t.Context(), `INSERT INTO alert_rules (tenant_id, user_id, bullish, bearish, on_confirm, telegram) VALUES ($1, $2, true, true, false, false)`, b.tenant, b.id)
		assertCode(t, err, insufficientPrivilege)
	})
}

func TestAlertRepositoryKeepsThePreviewsOfTheDay(t *testing.T) {
	a, b := seedUser(t), seedUser(t)
	var r postgres.AlertRepository
	ana, bia := uuid.MustParse(a.id), uuid.MustParse(b.id)
	inA, inB := inTenantOf(t, a.tenant), inTenantOf(t, b.tenant)
	tenantA := uuid.MustParse(a.tenant)
	today, at := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 28, 15, 42, 0, 0, time.UTC)
	preview := alerts.Notification{ID: uuid.New(), UserID: ana, Kind: alerts.Previewed, Ticker: "PETR4", Setup: chart.RSIEarlyBreakout,
		Direction: chart.Bullish, Date: today, Level: new(43.0), Price: new(41.6), Source: alerts.Profit, QuotedAt: &at, CreatedAt: at}
	inA(func(ctx context.Context) error {
		if added, err := r.AddNotification(ctx, tenantA, preview); err != nil || !added {
			t.Fatalf("AddNotification() = %v, %v", added, err)
		}
		again := preview
		again.ID, again.Price = uuid.New(), new(41.8)
		if added, err := r.AddNotification(ctx, tenantA, again); err != nil || added {
			t.Errorf("twice a day = %v, %v", added, err)
		}
		yesterday := preview
		yesterday.ID, yesterday.Date = uuid.New(), today.AddDate(0, 0, -1)
		detected := preview
		detected.ID, detected.Kind, detected.Price, detected.Source, detected.QuotedAt = uuid.New(), alerts.Detected, nil, "", nil
		for _, n := range []alerts.Notification{yesterday, detected} {
			if _, err := r.AddNotification(ctx, tenantA, n); err != nil {
				return err
			}
		}
		got, err := r.Previews(ctx, ana, today, 50)
		if err != nil || len(got) != 1 || got[0].ID != preview.ID || *got[0].Price != 41.6 || got[0].Source != alerts.Profit ||
			!got[0].QuotedAt.Equal(at) {
			t.Errorf("Previews() = %+v, %v", got, err)
		}
		return nil
	})
	// A preview without the price it read is refused.
	bad := preview
	bad.ID, bad.Ticker, bad.Price = uuid.New(), "VALE3", nil
	err := postgres.NewTransactor(openAs(t, pgtest.AppRole)).WithTenant(t.Context(), tenantA, func(ctx context.Context) error {
		_, err := r.AddNotification(ctx, tenantA, bad)
		return err
	})
	if err == nil {
		t.Error("a preview without a price was kept")
	}
	inB(func(ctx context.Context) error {
		got, err := r.Previews(ctx, ana, today, 50)
		if err != nil || len(got) != 0 {
			t.Errorf("tenant B sees the previews of A: %+v, %v", got, err)
		}
		mine, err := r.Previews(ctx, bia, today, 50)
		if err != nil || len(mine) != 0 {
			t.Errorf("Previews() of B = %+v, %v", mine, err)
		}
		return nil
	})
}
