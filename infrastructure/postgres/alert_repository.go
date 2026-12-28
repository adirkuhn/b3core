package postgres

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// AlertRepository implements alerts.Repository and alerts.Chats.
type AlertRepository struct{}

var (
	_ alerts.Repository = AlertRepository{}
	_ alerts.Chats      = AlertRepository{}
)

type ruleRow struct {
	UserID      uuid.UUID
	Bullish     bool
	Bearish     bool
	Tickers     string // a JSON array
	OnConfirm   bool
	Telegram    bool
	WatchLevels bool
	WatchSetups bool
	WatchIdeas  bool
	Journal     bool
	UpdatedAt   time.Time
}

func (r ruleRow) toDomain() alerts.Rule {
	var tickers []string
	_ = json.Unmarshal([]byte(r.Tickers), &tickers) // PostgreSQL wrote it
	return alerts.Rule{UserID: r.UserID, RuleInput: alerts.RuleInput{Bullish: r.Bullish, Bearish: r.Bearish, Tickers: tickers,
		OnConfirm: r.OnConfirm, Telegram: r.Telegram, WatchLevels: r.WatchLevels, WatchSetups: r.WatchSetups, WatchIdeas: r.WatchIdeas,
		Journal: r.Journal},
		UpdatedAt: r.UpdatedAt}
}

const ruleColumns = "user_id, bullish, bearish, array_to_json(tickers)::text AS tickers, on_confirm, telegram, " +
	"watch_levels, watch_setups, watch_ideas, journal, updated_at"

// Rule implements alerts.Repository.
func (AlertRepository) Rule(ctx context.Context, user uuid.UUID) (alerts.Rule, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return alerts.Rule{}, err
	}
	var rows []ruleRow
	if err := tx.Raw("SELECT "+ruleColumns+" FROM alert_rules WHERE user_id = ?", user).Scan(&rows).Error; err != nil {
		return alerts.Rule{}, fmt.Errorf("read alert rule: %w", err)
	}
	if len(rows) == 0 {
		return alerts.Rule{}, alerts.ErrNoRule
	}
	return rows[0].toDomain(), nil
}

// SaveRule implements alerts.Repository.
func (AlertRepository) SaveRule(ctx context.Context, tenant uuid.UUID, r alerts.Rule) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	tickers := r.Tickers
	if tickers == nil {
		tickers = []string{}
	}
	encoded, err := json.Marshal(tickers)
	if err != nil {
		return err
	}
	err = tx.Exec(`INSERT INTO alert_rules (tenant_id, user_id, bullish, bearish, tickers, on_confirm, telegram,
			watch_levels, watch_setups, watch_ideas, journal, updated_at)
		VALUES (?, ?, ?, ?, ARRAY(SELECT json_array_elements_text(?::json)), ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET bullish = excluded.bullish, bearish = excluded.bearish, tickers = excluded.tickers,
			on_confirm = excluded.on_confirm, telegram = excluded.telegram, watch_levels = excluded.watch_levels,
			watch_setups = excluded.watch_setups, watch_ideas = excluded.watch_ideas, journal = excluded.journal,
			updated_at = excluded.updated_at`,
		tenant, r.UserID, r.Bullish, r.Bearish, string(encoded), r.OnConfirm, r.Telegram, r.WatchLevels, r.WatchSetups, r.WatchIdeas,
		r.Journal, r.UpdatedAt).Error
	if err != nil {
		return fmt.Errorf("save alert rule: %w", err)
	}
	return nil
}

// RemoveRule implements alerts.Repository.
func (AlertRepository) RemoveRule(ctx context.Context, user uuid.UUID) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	removed := tx.Exec("DELETE FROM alert_rules WHERE user_id = ?", user)
	return removed.RowsAffected > 0, removed.Error
}

// Rules implements alerts.Repository.
func (AlertRepository) Rules(ctx context.Context) ([]alerts.Rule, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []ruleRow
	if err := tx.Raw("SELECT " + ruleColumns + " FROM alert_rules ORDER BY user_id").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read alert rules: %w", err)
	}
	return mapped(rows, ruleRow.toDomain), nil
}

// Tenants implements alerts.Repository.
func (AlertRepository) Tenants(ctx context.Context, ticker string, direction chart.Direction, kind chart.SignalKind) ([]uuid.UUID, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var tenants []uuid.UUID
	err = tx.Raw("SELECT t FROM alert_tenants(?, ?, ?) t ORDER BY t", ticker, string(direction), kind == chart.SignalConfirmed).
		Scan(&tenants).Error
	if err != nil {
		return nil, fmt.Errorf("find alert tenants: %w", err)
	}
	return tenants, nil
}

type notificationRow struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Kind        string
	Ticker      string
	Setup       *string
	Direction   *string
	Date        time.Time
	Level       *float64
	ConfirmedOn *time.Time
	Mark        *string
	Price       *float64
	Structure   *string
	Cost        *float64
	Expiry      *time.Time
	TradeID     *uuid.UUID
	Leg         *string
	Quantity    *int64
	Source      *string
	QuotedAt    *time.Time
	CreatedAt   time.Time
	ReadAt      *time.Time
	Unread      int
}

func text(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func (r notificationRow) toDomain() alerts.Notification {
	n := alerts.Notification{ID: r.ID, UserID: r.UserID, Kind: alerts.Kind(r.Kind), Ticker: r.Ticker, Date: r.Date,
		Setup: chart.SetupName(text(r.Setup)), Direction: chart.Direction(text(r.Direction)), ConfirmedOn: r.ConfirmedOn, Level: r.Level,
		Mark: alerts.Mark(text(r.Mark)), Price: r.Price, Structure: text(r.Structure), Cost: r.Cost, Expiry: r.Expiry,
		CreatedAt: r.CreatedAt, ReadAt: r.ReadAt, Leg: text(r.Leg),
		Source: alerts.Source(text(r.Source)), QuotedAt: r.QuotedAt}
	if r.TradeID != nil {
		n.TradeID = *r.TradeID
	}
	if r.Quantity != nil {
		n.Quantity = *r.Quantity
	}
	return n
}

const notificationColumns = "id, user_id, kind, ticker, setup, direction, date, level, confirmed_on, mark, price, structure, cost, expiry, " +
	"trade_id, leg, quantity, source, quoted_at, created_at, read_at"

// AddNotification implements alerts.Repository.
func (AlertRepository) AddNotification(ctx context.Context, tenant uuid.UUID, n alerts.Notification) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	added := tx.Exec(`INSERT INTO notifications (id, tenant_id, user_id, kind, ticker, setup, direction, date, level, confirmed_on,
			mark, price, structure, cost, expiry, trade_id, leg, quantity, source, quoted_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?::date, ?, ?::date, ?, ?, ?, ?, ?::date, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		n.ID, tenant, n.UserID, string(n.Kind), n.Ticker, optional(string(n.Setup)), optional(string(n.Direction)), n.Date.Format(time.DateOnly),
		n.Level, day(n.ConfirmedOn), optional(string(n.Mark)), n.Price, optional(n.Structure), n.Cost, day(n.Expiry),
		tradeOf(n.TradeID), optional(n.Leg), quantityOf(n.Quantity), optional(string(n.Source)), n.QuotedAt, n.CreatedAt)
	if added.Error != nil {
		return false, fmt.Errorf("add notification: %w", added.Error)
	}
	return added.RowsAffected > 0, nil
}

// optional is NULL for an empty text.
func optional(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func day(d *time.Time) *string {
	if d == nil {
		return nil
	}
	return new(d.Format(time.DateOnly))
}

// Notifications implements alerts.Repository.
func (AlertRepository) Notifications(ctx context.Context, user uuid.UUID, limit int) ([]alerts.Notification, int, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, 0, err
	}
	var rows []notificationRow
	err = tx.Raw("SELECT "+notificationColumns+" FROM notifications WHERE user_id = ? ORDER BY created_at DESC, id DESC LIMIT ?", user, limit).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("read notifications: %w", err)
	}
	var unread int
	err = tx.Raw("SELECT count(*) FROM notifications WHERE user_id = ? AND read_at IS NULL", user).Scan(&unread).Error
	return mapped(rows, notificationRow.toDomain), unread, err
}

// Previews implements alerts.Repository.
func (AlertRepository) Previews(ctx context.Context, user uuid.UUID, session time.Time, limit int) ([]alerts.Notification, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []notificationRow
	err = tx.Raw("SELECT "+notificationColumns+" FROM notifications WHERE user_id = ? AND kind = ? AND date = ?::date "+
		"ORDER BY created_at DESC, id DESC LIMIT ?", user, string(alerts.Previewed), session.Format(time.DateOnly), limit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read previews: %w", err)
	}
	return mapped(rows, notificationRow.toDomain), nil
}

// Notification implements alerts.Repository.
func (AlertRepository) Notification(ctx context.Context, id uuid.UUID) (alerts.Notification, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return alerts.Notification{}, err
	}
	var rows []notificationRow
	if err := tx.Raw("SELECT "+notificationColumns+" FROM notifications WHERE id = ?", id).Scan(&rows).Error; err != nil {
		return alerts.Notification{}, fmt.Errorf("read notification: %w", err)
	}
	if len(rows) == 0 {
		return alerts.Notification{}, alerts.ErrNotFound
	}
	return rows[0].toDomain(), nil
}

// MarkRead implements alerts.Repository.
func (AlertRepository) MarkRead(ctx context.Context, user uuid.UUID, at time.Time) (int, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return 0, err
	}
	marked := tx.Exec("UPDATE notifications SET read_at = ? WHERE user_id = ? AND read_at IS NULL", at, user)
	return int(marked.RowsAffected), marked.Error
}

// Chat implements alerts.Chats.
func (AlertRepository) Chat(ctx context.Context, user uuid.UUID) (int64, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return 0, err
	}
	var chats []int64
	if err := tx.Raw("SELECT chat_id FROM telegram_links WHERE user_id = ?", user).Scan(&chats).Error; err != nil {
		return 0, fmt.Errorf("read chat: %w", err)
	}
	if len(chats) == 0 {
		return 0, alerts.ErrNotLinked
	}
	return chats[0], nil
}

// SaveCode implements alerts.Chats.
func (AlertRepository) SaveCode(ctx context.Context, owner alerts.Tenancy, hash []byte, expires time.Time) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	if err := tx.Exec("DELETE FROM telegram_codes WHERE user_id = ?", owner.UserID).Error; err != nil {
		return fmt.Errorf("remove earlier codes: %w", err)
	}
	// GORM spreads a byte slice like any slice, so the hash goes as hex.
	err = tx.Exec("INSERT INTO telegram_codes (code_hash, tenant_id, user_id, expires_at) VALUES (decode(?, 'hex'), ?, ?, ?)",
		hex.EncodeToString(hash), owner.TenantID, owner.UserID, expires).Error
	if err != nil {
		return fmt.Errorf("save code: %w", err)
	}
	return nil
}

// CodeOwner implements alerts.Chats.
func (AlertRepository) CodeOwner(ctx context.Context, hash []byte) (alerts.Tenancy, bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return alerts.Tenancy{}, false, err
	}
	var rows []struct {
		TenantID uuid.UUID
		UserID   uuid.UUID
	}
	if err := tx.Raw("SELECT tenant_id, user_id FROM telegram_code_owner(decode(?, 'hex'))", hex.EncodeToString(hash)).Scan(&rows).Error; err != nil {
		return alerts.Tenancy{}, false, fmt.Errorf("find code owner: %w", err)
	}
	if len(rows) == 0 {
		return alerts.Tenancy{}, false, nil
	}
	return alerts.Tenancy{TenantID: rows[0].TenantID, UserID: rows[0].UserID}, true, nil
}

// Link implements alerts.Chats.
func (AlertRepository) Link(ctx context.Context, owner alerts.Tenancy, chat int64) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	err = tx.Exec(`INSERT INTO telegram_links (tenant_id, user_id, chat_id) VALUES (?, ?, ?)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET chat_id = excluded.chat_id, linked_at = now()`, owner.TenantID, owner.UserID, chat).Error
	if err != nil {
		return fmt.Errorf("link chat: %w", err)
	}
	return tx.Exec("DELETE FROM telegram_codes WHERE user_id = ?", owner.UserID).Error
}

// Unlink implements alerts.Chats.
func (AlertRepository) Unlink(ctx context.Context, user uuid.UUID) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	removed := tx.Exec("DELETE FROM telegram_links WHERE user_id = ?", user)
	if removed.Error != nil {
		return false, errors.Join(errors.New("unlink chat"), removed.Error)
	}
	return removed.RowsAffected > 0, nil
}

func mapped[S, T any](items []S, view func(S) T) []T {
	out := make([]T, len(items))
	for i, item := range items {
		out[i] = view(item)
	}
	return out
}

// tradeOf is NULL for a notification of no trade.
func tradeOf(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func quantityOf(q int64) *int64 {
	if q == 0 {
		return nil
	}
	return &q
}

// Told implements journal checks: whether a kind was told for a trade since
// a time, for one leg when leg is not empty.
func (AlertRepository) Told(ctx context.Context, trade uuid.UUID, kind alerts.Kind, leg string, since time.Time) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	var told bool
	if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM notifications WHERE trade_id = ? AND kind = ? AND coalesce(leg, '') = ? AND created_at >= ?)`,
		trade, string(kind), leg, since).Scan(&told).Error; err != nil {
		return false, fmt.Errorf("told: %w", err)
	}
	return told, nil
}
