package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// TradeRepository implements journal.Trades.
type TradeRepository struct{}

var _ journal.Trades = TradeRepository{}

const selectTrades = `SELECT t.id, t.user_id, t.suggestion_id, s.underlying, s.structure, s.expiry, t.quantity, t.entry_price, t.opened_on,
		t.exit_price, t.closed_on, t.exit_reason, t.notes, t.created_at
	FROM trades t JOIN suggestions s ON s.id = t.suggestion_id
	WHERE t.user_id = ? `

type tradeRow struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	SuggestionID uuid.UUID
	Underlying   string
	Structure    string
	Expiry       time.Time
	Quantity     int64
	EntryPrice   float64
	OpenedOn     time.Time
	ExitPrice    *float64
	ClosedOn     *time.Time
	ExitReason   *string
	Notes        string
	CreatedAt    time.Time
}

func (r tradeRow) toDomain() journal.Trade {
	t := journal.Trade{ID: r.ID, UserID: r.UserID, SuggestionID: r.SuggestionID, Underlying: r.Underlying,
		Structure: strategy.Structure(r.Structure), ExpiresOn: r.Expiry, Quantity: r.Quantity, EntryPrice: r.EntryPrice,
		OpenedOn: r.OpenedOn, Notes: r.Notes, CreatedAt: r.CreatedAt}
	if r.ClosedOn != nil {
		t.Exit = &journal.Exit{Price: *r.ExitPrice, Day: *r.ClosedOn, Reason: journal.Reason(*r.ExitReason)}
	}
	return t
}

// Add implements journal.Trades.
func (TradeRepository) Add(ctx context.Context, tenantID uuid.UUID, t journal.Trade) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	err = tx.Exec(`INSERT INTO trades (id, tenant_id, user_id, suggestion_id, quantity, entry_price, opened_on, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, tenantID, t.UserID, t.SuggestionID, t.Quantity, t.EntryPrice, t.OpenedOn, t.Notes, t.CreatedAt).Error
	if err != nil {
		return fmt.Errorf("add trade: %w", err)
	}
	return nil
}

// List implements journal.Trades.
func (TradeRepository) List(ctx context.Context, userID uuid.UUID, f journal.Filter) ([]journal.Trade, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	query, args := selectTrades, []any{userID}
	if f.Closed != nil {
		query, args = query+"AND (t.closed_on IS NOT NULL) = ? ", append(args, *f.Closed)
	}
	if f.Before.Valid {
		query, args = query+"AND t.id < ? ", append(args, f.Before.UUID)
	}
	var rows []tradeRow
	if err := tx.Raw(query+"ORDER BY t.id DESC LIMIT ?", append(args, f.Limit)...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	trades := make([]journal.Trade, len(rows))
	for i, r := range rows {
		trades[i] = r.toDomain()
	}
	return trades, nil
}

// Find implements journal.Trades.
func (TradeRepository) Find(ctx context.Context, userID, id uuid.UUID) (journal.Trade, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return journal.Trade{}, err
	}
	var row tradeRow
	found := tx.Raw(selectTrades+"AND t.id = ?", userID, id).Scan(&row)
	if found.Error == nil && found.RowsAffected == 0 {
		return journal.Trade{}, journal.ErrNotFound
	}
	return row.toDomain(), found.Error
}

// SaveExit implements journal.Trades.
func (TradeRepository) SaveExit(ctx context.Context, t journal.Trade) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	saved := tx.Exec(`UPDATE trades SET exit_price = ?, closed_on = ?, exit_reason = ?
		WHERE user_id = ? AND id = ? AND closed_on IS NULL`, t.Exit.Price, t.Exit.Day, t.Exit.Reason, t.UserID, t.ID)
	if saved.Error == nil && saved.RowsAffected == 0 {
		return journal.ErrClosed
	}
	return saved.Error
}

// Summary implements journal.Trades.
func (TradeRepository) Summary(ctx context.Context, userID uuid.UUID) (journal.Summary, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return journal.Summary{}, err
	}
	var s journal.Summary
	err = tx.Raw(`SELECT count(*) FILTER (WHERE status = 'executed') AS executed, count(*) FILTER (WHERE status = 'ignored') AS ignored
		FROM suggestions WHERE user_id = ?`, userID).Row().Scan(&s.Executed, &s.Ignored)
	if err != nil {
		return journal.Summary{}, err
	}
	return s, tx.Raw(`SELECT s.structure, count(*) AS trades, count(*) FILTER (WHERE t.exit_price > t.entry_price) AS wins,
			sum((t.exit_price - t.entry_price) * t.quantity) AS profit
		FROM trades t JOIN suggestions s ON s.id = t.suggestion_id
		WHERE t.user_id = ? AND t.closed_on IS NOT NULL GROUP BY s.structure ORDER BY s.structure`, userID).Scan(&s.Results).Error
}
