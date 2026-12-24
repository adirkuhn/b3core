package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// WatchRepository keeps the watchlists.
type WatchRepository struct{}

var _ watch.Repository = WatchRepository{}

type watchItemRow struct {
	UserID    uuid.UUID
	Ticker    string
	BuyBelow  *float64
	SellAbove *float64
	UpdatedAt time.Time
}

type watchEntryRow struct {
	UserID    uuid.UUID
	Ticker    string
	Structure string
	Target    float64
	UpdatedAt time.Time
}

// lockUser makes the changes of a user's list wait for each other, so that a
// limit counted in one transaction holds.
func lockUser(ctx context.Context, user uuid.UUID) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "watch:"+user.String()).Error; err != nil {
		return fmt.Errorf("lock the watchlist: %w", err)
	}
	return nil
}

// read returns the items of one user, or of every user of the tenant for uuid.Nil.
func (WatchRepository) read(ctx context.Context, user uuid.UUID) (map[uuid.UUID][]watch.Item, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var items []watchItemRow
	err = tx.Raw(`SELECT user_id, ticker, buy_below, sell_above, updated_at FROM watch_items
		WHERE (?::uuid IS NULL OR user_id = ?::uuid) ORDER BY user_id, ticker`, nullUUID(user), nullUUID(user)).Scan(&items).Error
	if err != nil {
		return nil, fmt.Errorf("read watchlist: %w", err)
	}
	var entries []watchEntryRow
	err = tx.Raw(`SELECT user_id, ticker, structure, target, updated_at FROM watch_entries
		WHERE (?::uuid IS NULL OR user_id = ?::uuid) ORDER BY user_id, ticker, structure`, nullUUID(user), nullUUID(user)).Scan(&entries).Error
	if err != nil {
		return nil, fmt.Errorf("read watch entries: %w", err)
	}
	type key struct {
		user   uuid.UUID
		ticker string
	}
	byItem := map[key][]watch.Entry{}
	for _, e := range entries {
		k := key{e.UserID, e.Ticker}
		byItem[k] = append(byItem[k], watch.Entry{Structure: strategy.Structure(e.Structure), Target: e.Target, UpdatedAt: e.UpdatedAt})
	}
	out := map[uuid.UUID][]watch.Item{}
	for _, i := range items {
		out[i.UserID] = append(out[i.UserID], watch.Item{Ticker: i.Ticker, BuyBelow: i.BuyBelow, SellAbove: i.SellAbove,
			Entries: byItem[key{i.UserID, i.Ticker}], UpdatedAt: i.UpdatedAt})
	}
	return out, nil
}

func nullUUID(id uuid.UUID) *string {
	if id == uuid.Nil {
		return nil
	}
	return new(id.String())
}

// List implements watch.Repository.
func (r WatchRepository) List(ctx context.Context, user uuid.UUID) ([]watch.Item, error) {
	if user == uuid.Nil {
		return nil, fmt.Errorf("list watchlist: no user")
	}
	all, err := r.read(ctx, user)
	return all[user], err
}

// All implements watch.Repository.
func (r WatchRepository) All(ctx context.Context) (map[uuid.UUID][]watch.Item, error) {
	return r.read(ctx, uuid.Nil)
}

// Save implements watch.Repository.
func (WatchRepository) Save(ctx context.Context, owner watch.Owner, item watch.Item) (watch.Item, error) {
	if err := lockUser(ctx, owner.UserID); err != nil {
		return watch.Item{}, err
	}
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return watch.Item{}, err
	}
	var others int64
	err = tx.Raw("SELECT count(*) FROM watch_items WHERE user_id = ? AND ticker <> ?", owner.UserID, item.Ticker).Scan(&others).Error
	if err != nil {
		return watch.Item{}, fmt.Errorf("count watchlist: %w", err)
	}
	if others >= watch.MaxItems {
		return watch.Item{}, fmt.Errorf("%w: at most %d shares", watch.ErrFull, watch.MaxItems)
	}
	var row watchItemRow
	err = tx.Raw(`INSERT INTO watch_items (tenant_id, user_id, ticker, buy_below, sell_above) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id, ticker) DO UPDATE SET buy_below = excluded.buy_below, sell_above = excluded.sell_above,
			updated_at = now()
		RETURNING user_id, ticker, buy_below, sell_above, updated_at`,
		owner.TenantID, owner.UserID, item.Ticker, item.BuyBelow, item.SellAbove).Scan(&row).Error
	if err != nil {
		return watch.Item{}, fmt.Errorf("save watch item: %w", err)
	}
	item.BuyBelow, item.SellAbove, item.UpdatedAt = row.BuyBelow, row.SellAbove, row.UpdatedAt
	return item, nil
}

// Remove implements watch.Repository. The entries of the share go with it.
func (WatchRepository) Remove(ctx context.Context, user uuid.UUID, ticker string) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	removed := tx.Exec("DELETE FROM watch_items WHERE user_id = ? AND ticker = ?", user, ticker)
	if removed.Error != nil {
		return false, fmt.Errorf("remove watch item: %w", removed.Error)
	}
	return removed.RowsAffected > 0, nil
}

// SaveEntry implements watch.Repository.
func (WatchRepository) SaveEntry(ctx context.Context, owner watch.Owner, ticker string, entry watch.Entry) (watch.Entry, error) {
	if err := lockUser(ctx, owner.UserID); err != nil {
		return watch.Entry{}, err
	}
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return watch.Entry{}, err
	}
	var counts struct {
		Watched int64
		Others  int64
	}
	err = tx.Raw(`SELECT (SELECT count(*) FROM watch_items WHERE user_id = ? AND ticker = ?) AS watched,
			(SELECT count(*) FROM watch_entries WHERE user_id = ? AND ticker = ? AND structure <> ?) AS others`,
		owner.UserID, ticker, owner.UserID, ticker, string(entry.Structure)).Scan(&counts).Error
	if err != nil {
		return watch.Entry{}, fmt.Errorf("count watch entries: %w", err)
	}
	if counts.Watched == 0 {
		return watch.Entry{}, fmt.Errorf("%w: %s is not watched", watch.ErrNotFound, ticker)
	}
	if counts.Others >= watch.MaxEntries {
		return watch.Entry{}, fmt.Errorf("%w: at most %d structures on a share", watch.ErrFull, watch.MaxEntries)
	}
	var row watchEntryRow
	err = tx.Raw(`INSERT INTO watch_entries (tenant_id, user_id, ticker, structure, target) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id, ticker, structure) DO UPDATE SET target = excluded.target, updated_at = now()
		RETURNING user_id, ticker, structure, target, updated_at`,
		owner.TenantID, owner.UserID, ticker, string(entry.Structure), entry.Target).Scan(&row).Error
	if err != nil {
		return watch.Entry{}, fmt.Errorf("save watch entry: %w", err)
	}
	entry.Target, entry.UpdatedAt = row.Target, row.UpdatedAt
	return entry, nil
}

// RemoveEntry implements watch.Repository.
func (WatchRepository) RemoveEntry(ctx context.Context, user uuid.UUID, ticker string, s strategy.Structure) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	removed := tx.Exec("DELETE FROM watch_entries WHERE user_id = ? AND ticker = ? AND structure = ?", user, ticker, string(s))
	if removed.Error != nil {
		return false, fmt.Errorf("remove watch entry: %w", removed.Error)
	}
	return removed.RowsAffected > 0, nil
}

// Tenants implements watch.Repository.
func (WatchRepository) Tenants(ctx context.Context) ([]uuid.UUID, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var tenants []uuid.UUID
	if err := tx.Raw("SELECT t FROM watch_tenants() t ORDER BY t").Scan(&tenants).Error; err != nil {
		return nil, fmt.Errorf("find tenants with a watchlist: %w", err)
	}
	return tenants, nil
}
