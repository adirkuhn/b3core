package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// RealtimeFocusRepository implements realtime.FocusStore.
type RealtimeFocusRepository struct{}

var _ realtime.FocusStore = RealtimeFocusRepository{}

// Mark implements realtime.FocusStore.
func (RealtimeFocusRepository) Mark(ctx context.Context, tenant, user uuid.UUID, ticker string, until time.Time) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO realtime_focus (tenant_id, user_id, ticker, until) VALUES (?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id, ticker) DO UPDATE SET until = greatest(realtime_focus.until, excluded.until)`,
		tenant, user, ticker, until).Error; err != nil {
		return fmt.Errorf("mark the focus: %w", err)
	}
	return nil
}

// Active implements realtime.FocusStore.
func (RealtimeFocusRepository) Active(ctx context.Context, user uuid.UUID, at time.Time) ([]realtime.Focus, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Ticker string
		Until  time.Time
	}
	if err := tx.Raw(`SELECT ticker, until FROM realtime_focus WHERE user_id = ? AND until >= ? ORDER BY until, ticker COLLATE "C" LIMIT ?`,
		user, at, realtime.MaxFocus+1).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the focus: %w", err)
	}
	out := make([]realtime.Focus, len(rows))
	for i, r := range rows {
		out[i] = realtime.Focus{Ticker: r.Ticker, Until: r.Until.UTC()}
	}
	return out, nil
}

// Remove implements realtime.FocusStore.
func (RealtimeFocusRepository) Remove(ctx context.Context, user uuid.UUID, tickers []string, before time.Time) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	list := tickerList(append([]string{}, tickers...))
	if err := tx.Exec(`DELETE FROM realtime_focus WHERE user_id = ? AND (until < ? OR ticker IN (SELECT json_array_elements_text(?::json)))`,
		user, before, *list).Error; err != nil {
		return fmt.Errorf("remove the focus: %w", err)
	}
	return nil
}
