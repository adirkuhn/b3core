package postgres_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/observability"
	"github.com/adirkuhn/b3core/domain/observability"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestObservabilityQueries(t *testing.T) {
	if _, err := pgtest.ConnectAsAdmin(t).Exec(t.Context(), "TRUNCATE tenants, domain_events, outbox, processed_events, dead_letters, users, api_keys, sessions, system_configs, strategy_configs, custom_strategies, suggestions, trades, trade_legs, portfolio_imports, portfolio_movements, alert_rules, notifications, telegram_links, telegram_codes, watch_items, watch_entries, realtime_bars, realtime_quotes, realtime_quote_minutes, realtime_focus"); err != nil {
		t.Fatal(err)
	}
	if _, err := pgtest.ConnectAsAdmin(t).Exec(t.Context(), "INSERT INTO tenants (id, name) VALUES ($1, 'System')", systemTenant); err != nil {
		t.Fatal(err)
	}
	seeds := map[uuid.UUID]seeded{}
	for range 5 {
		s := seed(t)
		seeds[uuid.MustParse(s.event)] = s
	}
	db, err := postgres.Open(pgtest.RoleDSN(t, pgtest.AdminRole))
	if err != nil {
		t.Fatal(err)
	}
	q := postgres.NewObservabilityQueries(db)
	ctx := t.Context()

	t.Run("event pages", func(t *testing.T) {
		seen, cursor := map[uuid.UUID]bool{}, ""
		for _, size := range []int{2, 2, 1} {
			page, err := q.Events(ctx, app.EventFilter{Limit: 2, Cursor: cursor})
			if err != nil || len(page.Items) != size || (page.NextCursor == "") != (size == 1) {
				t.Fatalf("page = %+v, %v, want %d items", page, err, size)
			}
			for _, e := range page.Items {
				if seen[e.ID] || e.TenantID.String() != seeds[e.ID].tenant || e.Delivery != "pending" || e.Type == "" {
					t.Errorf("event = %+v", e)
				}
				seen[e.ID] = true
			}
			cursor = page.NextCursor
		}
	})
	var one seeded
	for _, one = range seeds {
		break
	}
	t.Run("event filters", func(t *testing.T) {
		page, err := q.Events(ctx, app.EventFilter{Limit: 9, TenantID: uuid.NullUUID{UUID: uuid.MustParse(one.tenant), Valid: true}})
		if err != nil || len(page.Items) != 1 || page.Items[0].ID.String() != one.event {
			t.Errorf("by tenant = %+v, %v", page, err)
		}
		if page, err := q.Events(ctx, app.EventFilter{Limit: 9, Type: "a.b.c"}); err != nil || len(page.Items) != 0 {
			t.Errorf("by type = %+v, %v", page, err)
		}
	})
	t.Run("event detail", func(t *testing.T) {
		got, err := q.Event(ctx, uuid.MustParse(one.event))
		if err != nil || got.ID.String() != one.event || string(got.Payload) != "{}" || len(got.ProcessedBy) != 1 || got.ProcessedBy[0] != "test" {
			t.Errorf("Event() = %+v, %v", got, err)
		}
		if _, err := q.Event(ctx, uuid.New()); !errors.Is(err, app.ErrEventNotFound) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("outbox", func(t *testing.T) {
		if got, err := q.Outbox(ctx); err != nil || got.Pending != 5 || got.Published != 0 || got.Dead != 0 || got.OldestPendingAt == nil {
			t.Errorf("Outbox() = %+v, %v", got, err)
		}
	})
	t.Run("dead letters", func(t *testing.T) {
		seen, cursor := map[uuid.UUID]bool{}, ""
		for _, size := range []int{3, 2} {
			page, err := q.DeadLetters(ctx, app.DeadLetterFilter{Limit: 3, Cursor: cursor, Status: "open"})
			if err != nil || len(page.Items) != size || (page.NextCursor == "") != (size == 2) {
				t.Fatalf("page = %+v, %v, want %d items", page, err, size)
			}
			for _, d := range page.Items {
				if seen[d.ID] || d.Consumer != "test" || d.EventType == "" || d.ResolvedAt != nil {
					t.Errorf("dead letter = %+v", d)
				}
				seen[d.ID] = true
				if tenant, err := q.DeadLetterTenant(ctx, d.ID); err != nil || tenant != d.TenantID {
					t.Errorf("tenant = %v, %v, want %v", tenant, err, d.TenantID)
				}
			}
			cursor = page.NextCursor
		}
		if page, err := q.DeadLetters(ctx, app.DeadLetterFilter{Limit: 3, Status: "archived"}); err != nil || len(page.Items) != 0 {
			t.Errorf("archived = %+v, %v", page, err)
		}
		if _, err := q.DeadLetterTenant(ctx, uuid.New()); !errors.Is(err, observability.ErrDeadLetterNotFound) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("invalid cursor", func(t *testing.T) {
		for _, cursor := range []string{"x", "1_x", "'; DROP TABLE users; --"} {
			if _, err := q.Events(ctx, app.EventFilter{Limit: 1, Cursor: cursor}); !errors.Is(err, app.ErrInvalidCursor) {
				t.Errorf("events with %q: %v", cursor, err)
			}
			if _, err := q.DeadLetters(ctx, app.DeadLetterFilter{Limit: 1, Cursor: cursor}); !errors.Is(err, app.ErrInvalidCursor) {
				t.Errorf("dead letters with %q: %v", cursor, err)
			}
		}
	})
}
