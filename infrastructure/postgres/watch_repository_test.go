package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestWatchRepositoryKeepsItemsAndEntries(t *testing.T) {
	a := seedUser(t)
	var r postgres.WatchRepository
	owner := watch.Owner{TenantID: uuid.MustParse(a.tenant), UserID: uuid.MustParse(a.id)}
	inTenantOf(t, a.tenant)(func(ctx context.Context) error {
		item, _ := watch.NewItem("PETR4", new(36.0), nil)
		saved, err := r.Save(ctx, owner, item)
		if err != nil || saved.UpdatedAt.IsZero() {
			return fmt.Errorf("Save() = %+v, %w", saved, err)
		}
		entry, _ := watch.NewEntry("fence", -0.3)
		if _, err := r.SaveEntry(ctx, owner, "PETR4", entry); err != nil {
			return err
		}
		if _, err := r.SaveEntry(ctx, owner, "VALE3", entry); !errors.Is(err, watch.ErrNotFound) {
			t.Errorf("an entry on a share not watched: %v", err)
		}
		// Changing the levels keeps the entries.
		item.BuyBelow, item.SellAbove = nil, new(41.0)
		if _, err := r.Save(ctx, owner, item); err != nil {
			return err
		}
		got, err := r.List(ctx, owner.UserID)
		if err != nil || len(got) != 1 || got[0].BuyBelow != nil || *got[0].SellAbove != 41 || len(got[0].Entries) != 1 ||
			got[0].Entries[0].Target != -0.3 || got[0].Entries[0].Structure != "fence" {
			t.Errorf("List() = %+v, %v", got, err)
		}
		all, err := r.All(ctx)
		if err != nil || len(all[owner.UserID]) != 1 {
			t.Errorf("All() = %+v, %v", all, err)
		}
		if removed, err := r.RemoveEntry(ctx, owner.UserID, "PETR4", "fence"); !removed || err != nil {
			t.Errorf("RemoveEntry() = %v, %v", removed, err)
		}
		if removed, _ := r.RemoveEntry(ctx, owner.UserID, "PETR4", "fence"); removed {
			t.Error("an entry was removed twice")
		}
		if removed, err := r.Remove(ctx, owner.UserID, "PETR4"); !removed || err != nil {
			t.Errorf("Remove() = %v, %v", removed, err)
		}
		return nil
	})
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) error {
		tenants, err := r.Tenants(ctx)
		for _, id := range tenants {
			if id == owner.TenantID {
				t.Error("a tenant without items is listed")
			}
		}
		return err
	})
}

func TestAWatchlistHasALimit(t *testing.T) {
	a := seedUser(t)
	var r postgres.WatchRepository
	owner := watch.Owner{TenantID: uuid.MustParse(a.tenant), UserID: uuid.MustParse(a.id)}
	inTenantOf(t, a.tenant)(func(ctx context.Context) error {
		for i := range watch.MaxItems {
			item, err := watch.NewItem(fmt.Sprintf("AB%02d3", i), nil, nil)
			if err != nil {
				return err
			}
			if _, err := r.Save(ctx, owner, item); err != nil {
				return err
			}
		}
		item, _ := watch.NewItem("ZZZZ3", nil, nil)
		if _, err := r.Save(ctx, owner, item); !errors.Is(err, watch.ErrFull) {
			t.Errorf("one past the limit: %v", err)
		}
		// Changing a share already watched is no new item.
		again, _ := watch.NewItem("AB003", new(1.0), nil)
		if _, err := r.Save(ctx, owner, again); err != nil {
			t.Errorf("change at the limit: %v", err)
		}
		for i := range watch.MaxEntries {
			entry, _ := watch.NewEntry("fence", float64(i))
			entry.Structure = strategy.Structure(watchStructures[i])
			if _, err := r.SaveEntry(ctx, owner, "AB003", entry); err != nil {
				return err
			}
		}
		extra, _ := watch.NewEntry("iron_condor", 1)
		if _, err := r.SaveEntry(ctx, owner, "AB003", extra); !errors.Is(err, watch.ErrFull) {
			t.Errorf("one entry past the limit: %v", err)
		}
		return nil
	})
}

var watchStructures = []string{"fence", "thl", "thl_mesh", "slide", "collar", "covered_call", "leveraged_fence", "booster_vertical",
	"broken_wing_put", "short_put"}

func TestWatchTablesAreIsolated(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	a, b := seedUser(t), seedUser(t)
	for _, u := range []seededUser{a, b} {
		exec(t, owner, `INSERT INTO watch_items (tenant_id, user_id, ticker) VALUES ($1, $2, 'PETR4')`, u.tenant, u.id)
		exec(t, owner, `INSERT INTO watch_entries (tenant_id, user_id, ticker, structure, target) VALUES ($1, $2, 'PETR4', 'fence', 1)`, u.tenant, u.id)
	}
	app := connectAs(t, pgtest.AppRole)
	for _, table := range []string{"watch_items", "watch_entries"} {
		asTenant(t, app, a.tenant, func(tx pgx.Tx) {
			if n := count(t, tx, "SELECT count(*) FROM "+table+" WHERE tenant_id IN ($1, $2)", a.tenant, b.tenant); n != 1 {
				t.Errorf("%s: visible rows = %d, want only the tenant's own", table, n)
			}
			if n := exec(t, tx, "UPDATE "+table+" SET updated_at = now() WHERE tenant_id = $1", b.tenant); n != 0 {
				t.Errorf("%s: rows of the other tenant changed = %d", table, n)
			}
		})
		if n := count(t, app, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("%s without a tenant = %d", table, n)
		}
	}
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		_, err := tx.Exec(t.Context(), `INSERT INTO watch_items (tenant_id, user_id, ticker) VALUES ($1, $2, 'VALE3')`, b.tenant, b.id)
		assertCode(t, err, insufficientPrivilege)
	})
}
