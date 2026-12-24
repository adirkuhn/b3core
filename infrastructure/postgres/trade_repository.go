package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// TradeRepository implements journal.Trades.
type TradeRepository struct{}

var _ journal.Trades = TradeRepository{}

const tradesFrom = `SELECT t.id, t.user_id, t.suggestion_id, s.underlying, s.structure, s.expiry, t.quantity, t.entry_price, t.opened_on,
		t.exit_price, t.closed_on, t.exit_reason, t.notes, t.created_at, t.plan_stop_loss, t.plan_take_profit, t.plan_manage_at,
		t.plan_manage_from, t.plan_updated_at
	FROM trades t JOIN suggestions s ON s.id = t.suggestion_id `

const selectTrades = tradesFrom + "WHERE t.user_id = ? "

type tradeRow struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	SuggestionID   uuid.UUID
	Underlying     string
	Structure      string
	Expiry         time.Time
	Quantity       int64
	EntryPrice     float64
	OpenedOn       time.Time
	ExitPrice      *float64
	ClosedOn       *time.Time
	ExitReason     *string
	Notes          string
	CreatedAt      time.Time
	PlanStopLoss   *float64
	PlanTakeProfit *float64
	PlanManageAt   *float64
	PlanManageFrom *float64
	PlanUpdatedAt  *time.Time
}

func (r tradeRow) toDomain() journal.Trade {
	t := journal.Trade{ID: r.ID, UserID: r.UserID, SuggestionID: r.SuggestionID, Underlying: r.Underlying,
		Structure: strategy.Structure(r.Structure), ExpiresOn: r.Expiry, Quantity: r.Quantity, EntryPrice: r.EntryPrice,
		OpenedOn: r.OpenedOn, Notes: r.Notes, CreatedAt: r.CreatedAt}
	if r.ClosedOn != nil {
		t.Exit = &journal.Exit{Price: *r.ExitPrice, Day: *r.ClosedOn, Reason: journal.Reason(*r.ExitReason)}
	}
	if r.PlanUpdatedAt != nil {
		t.Plan = &journal.Plan{StopLoss: r.PlanStopLoss, TakeProfit: r.PlanTakeProfit, ManageAt: r.PlanManageAt, ManageFrom: r.PlanManageFrom,
			UpdatedAt: *r.PlanUpdatedAt}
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
	for _, l := range t.Legs {
		err := tx.Exec(`INSERT INTO trade_legs (tenant_id, trade_id, position, side, instrument, ticker, strike, expiry, quantity, entry_price)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			tenantID, t.ID, l.Position, l.Side, l.Instrument, l.Ticker, l.Strike, l.Expiry, l.Quantity, l.Entry).Error
		if err != nil {
			return fmt.Errorf("add trade leg: %w", err)
		}
	}
	return nil
}

type tradeLegRow struct {
	TradeID    uuid.UUID
	Position   int
	Side       string
	Instrument string
	Ticker     string
	Strike     float64
	Expiry     time.Time
	Quantity   int64
	EntryPrice int64
	ExitPrice  *int64
	ExitDay    *time.Time
	Dust       bool
}

func (r tradeLegRow) toDomain() journal.Leg {
	l := journal.Leg{Position: r.Position, Side: strategy.Side(r.Side), Instrument: strategy.Instrument(r.Instrument), Ticker: r.Ticker,
		Strike: r.Strike, Expiry: r.Expiry, Quantity: r.Quantity, Entry: journal.Price(r.EntryPrice)}
	if r.ExitDay != nil {
		l.Exit = &journal.LegExit{Price: journal.Price(*r.ExitPrice), Day: *r.ExitDay, Dust: r.Dust}
	}
	return l
}

// withLegs reads the legs of the trades in one query.
func withLegs(tx *gorm.DB, trades []journal.Trade) error {
	if len(trades) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(trades))
	for i, t := range trades {
		ids[i] = t.ID
	}
	var rows []tradeLegRow
	if err := tx.Raw(`SELECT trade_id, position, side, instrument, ticker, strike, expiry, quantity, entry_price, exit_price, exit_day, dust
		FROM trade_legs WHERE trade_id IN ? ORDER BY trade_id, position`, ids).Scan(&rows).Error; err != nil {
		return fmt.Errorf("trade legs: %w", err)
	}
	byTrade := map[uuid.UUID][]journal.Leg{}
	for _, r := range rows {
		byTrade[r.TradeID] = append(byTrade[r.TradeID], r.toDomain())
	}
	for i := range trades {
		trades[i].Legs = byTrade[trades[i].ID]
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
	return trades, withLegs(tx, trades)
}

// Find implements journal.Trades.
func (TradeRepository) Find(ctx context.Context, userID, id uuid.UUID) (journal.Trade, error) {
	return findTrade(ctx, userID, id, "")
}

// FindForUpdate implements journal.Trades.
func (TradeRepository) FindForUpdate(ctx context.Context, userID, id uuid.UUID) (journal.Trade, error) {
	return findTrade(ctx, userID, id, " FOR UPDATE OF t")
}

func findTrade(ctx context.Context, userID, id uuid.UUID, lock string) (journal.Trade, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return journal.Trade{}, err
	}
	var row tradeRow
	found := tx.Raw(selectTrades+"AND t.id = ?"+lock, userID, id).Scan(&row)
	if found.Error != nil {
		return journal.Trade{}, found.Error
	}
	if found.RowsAffected == 0 {
		return journal.Trade{}, journal.ErrNotFound
	}
	trades := []journal.Trade{row.toDomain()}
	return trades[0], withLegs(tx, trades)
}

// Save implements journal.Trades.
func (TradeRepository) Save(ctx context.Context, t journal.Trade) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	var price *float64
	var day *time.Time
	var reason *journal.Reason
	if t.Exit != nil {
		price, day, reason = &t.Exit.Price, &t.Exit.Day, &t.Exit.Reason
	}
	saved := tx.Exec(`UPDATE trades SET quantity = ?, entry_price = ?, opened_on = ?, notes = ?, exit_price = ?, closed_on = ?, exit_reason = ?
		WHERE user_id = ? AND id = ?`, t.Quantity, t.EntryPrice, t.OpenedOn, t.Notes, price, day, reason, t.UserID, t.ID)
	if saved.Error != nil {
		return fmt.Errorf("save trade: %w", saved.Error)
	}
	if saved.RowsAffected == 0 {
		return journal.ErrNotFound
	}
	for _, l := range t.Legs {
		var exitPrice *journal.Price
		var exitDay *time.Time
		dust := false
		if l.Exit != nil {
			exitPrice, exitDay, dust = &l.Exit.Price, &l.Exit.Day, l.Exit.Dust
		}
		err := tx.Exec(`UPDATE trade_legs SET quantity = ?, entry_price = ?, exit_price = ?, exit_day = ?, dust = ?
			WHERE trade_id = ? AND position = ?`, l.Quantity, l.Entry, exitPrice, exitDay, dust, t.ID, l.Position).Error
		if err != nil {
			return fmt.Errorf("save trade leg: %w", err)
		}
	}
	return nil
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

// SavePlan implements journal.Trades.
func (TradeRepository) SavePlan(ctx context.Context, t journal.Trade) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	var p journal.Plan
	var updated *time.Time
	if t.Plan != nil {
		p, updated = *t.Plan, &t.Plan.UpdatedAt
	}
	saved := tx.Exec(`UPDATE trades SET plan_stop_loss = ?, plan_take_profit = ?, plan_manage_at = ?, plan_manage_from = ?, plan_updated_at = ?
		WHERE user_id = ? AND id = ? AND closed_on IS NULL`, p.StopLoss, p.TakeProfit, p.ManageAt, p.ManageFrom, updated, t.UserID, t.ID)
	if saved.Error != nil {
		return fmt.Errorf("save plan: %w", saved.Error)
	}
	if saved.RowsAffected == 0 {
		return journal.ErrClosed
	}
	return nil
}

// Open returns the open trades of every user of the tenant, with their legs.
func (TradeRepository) Open(ctx context.Context) ([]journal.Trade, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []tradeRow
	if err := tx.Raw(tradesFrom + "WHERE t.closed_on IS NULL ORDER BY t.user_id, t.opened_on, t.id").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("open trades: %w", err)
	}
	trades := make([]journal.Trade, len(rows))
	for i, r := range rows {
		trades[i] = r.toDomain()
	}
	return trades, withLegs(tx, trades)
}

// Tenants returns the tenants with an open trade, through a function that
// sees past the policy and returns only their ids.
func (TradeRepository) Tenants(ctx context.Context) ([]uuid.UUID, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var tenants []uuid.UUID
	if err := tx.Raw("SELECT t FROM open_trade_tenants() t ORDER BY t").Scan(&tenants).Error; err != nil {
		return nil, fmt.Errorf("tenants with open trades: %w", err)
	}
	return tenants, nil
}
