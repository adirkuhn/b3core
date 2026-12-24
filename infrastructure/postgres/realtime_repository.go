package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// RealtimeRepository implements realtime.Repository.
type RealtimeRepository struct{}

var _ realtime.Repository = RealtimeRepository{}

// Save implements realtime.Repository in one statement.
func (RealtimeRepository) Save(ctx context.Context, tenant, user uuid.UUID, bars []realtime.Bar, received time.Time) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	type row struct {
		Ticker string    `json:"ticker"`
		At     time.Time `json:"at"`
		Open   float64   `json:"open"`
		High   float64   `json:"high"`
		Low    float64   `json:"low"`
		Close  float64   `json:"close"`
		Volume int64     `json:"volume"`
	}
	rows := make([]row, len(bars))
	for i, b := range bars {
		rows[i] = row{b.Ticker, b.At.UTC(), b.Open, b.High, b.Low, b.Close, b.Volume}
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	err = tx.Exec(`INSERT INTO realtime_bars (tenant_id, user_id, ticker, at, open, high, low, close, volume, received_at)
		SELECT ?, ?, b.ticker, b.at, b.open, b.high, b.low, b.close, b.volume, ?
		FROM json_to_recordset(?::json) AS b(ticker text, at timestamptz, open float8, high float8, low float8, close float8, volume bigint)
		ON CONFLICT (tenant_id, user_id, ticker, at) DO UPDATE SET open = excluded.open, high = excluded.high, low = excluded.low,
			close = excluded.close, volume = excluded.volume, received_at = excluded.received_at`,
		tenant, user, received, string(encoded)).Error
	if err != nil {
		return fmt.Errorf("save realtime bars: %w", err)
	}
	return nil
}

type realtimeRow struct {
	Ticker                 string
	At                     time.Time
	Open, High, Low, Close float64
	Volume                 int64
}

// Since implements realtime.Repository.
func (RealtimeRepository) Since(ctx context.Context, user uuid.UUID, ticker string, from time.Time, limit int) ([]realtime.Bar, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []realtimeRow
	if err := tx.Raw(`SELECT ticker, at, open, high, low, close, volume FROM (
			SELECT ticker, at, open, high, low, close, volume FROM realtime_bars
			WHERE user_id = ? AND ticker = ? AND at >= ? ORDER BY at DESC LIMIT ?) newest
		ORDER BY at`, user, ticker, from, limit).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read realtime bars: %w", err)
	}
	out := make([]realtime.Bar, len(rows))
	for i, r := range rows {
		out[i] = realtime.Bar{Ticker: r.Ticker, At: r.At.UTC(), Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Volume: r.Volume}
	}
	return out, nil
}

// Prune implements realtime.Repository.
func (RealtimeRepository) Prune(ctx context.Context, user uuid.UUID, before time.Time) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	if err := tx.Exec("DELETE FROM realtime_bars WHERE user_id = ? AND at < ?", user, before).Error; err != nil {
		return fmt.Errorf("prune realtime bars: %w", err)
	}
	return nil
}
