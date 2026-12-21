package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// AssetsOn implements market.Writer.
func (MarketRepository) AssetsOn(ctx context.Context, date time.Time) ([]market.AssetBar, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []barRow
	err = tx.Raw(`SELECT b.*, a.isin, a.name, a.class, a.kind FROM daily_bars b JOIN assets a USING (ticker)
		WHERE b.date = ? ORDER BY b.ticker`, date).Scan(&rows).Error
	return toBars(rows), err
}

// candleRow is a candle in the units of the table. See the migration
// create_intraday_bars.
type candleRow struct {
	Ticker   string    `json:"ticker"`
	Date     time.Time `json:"-"`
	Minute   int       `json:"minute"`
	Open     int64     `json:"open"`
	High     int64     `json:"high"`
	Low      int64     `json:"low"`
	Close    int64     `json:"close"`
	Trades   int       `json:"trades"`
	Quantity int64     `json:"quantity"`
	Volume   int64     `json:"volume"`
	// Provisional is only read.
	Provisional bool `json:"-"`
}

func toThousandths(reais float64) int64 { return int64(math.Round(reais * 1000)) }

// encodeCandles returns the candles as the JSON rows that the statements read.
func encodeCandles(days []market.IntradayDay) (string, error) {
	rows := []candleRow{}
	for _, d := range days {
		for _, b := range d.Bars {
			rows = append(rows, candleRow{Ticker: d.Ticker, Minute: b.Start.Hour()*60 + b.Start.Minute(),
				Open: toThousandths(b.Open), High: toThousandths(b.High), Low: toThousandths(b.Low), Close: toThousandths(b.Close),
				Trades: b.Trades, Quantity: b.Quantity, Volume: toThousandths(b.Volume)})
		}
	}
	encoded, err := json.Marshal(rows)
	return string(encoded), err
}

// SaveIntraday implements market.Writer.
func (MarketRepository) SaveIntraday(ctx context.Context, date time.Time, days []market.IntradayDay, complete bool) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	encoded, err := encodeCandles(days)
	if err != nil {
		return err
	}
	day := date.Format(time.DateOnly)
	err = tx.Exec(`INSERT INTO intraday_bars (ticker, date, minutes, opens, highs, lows, closes, trades, quantities, volumes)
		SELECT ticker, ?::date, array_agg(minute ORDER BY minute), array_agg(open ORDER BY minute), array_agg(high ORDER BY minute),
			array_agg(low ORDER BY minute), array_agg(close ORDER BY minute), array_agg(trades ORDER BY minute),
			array_agg(quantity ORDER BY minute), array_agg(volume ORDER BY minute)
		FROM json_to_recordset(?::json) AS r(ticker text, minute smallint, open integer, high integer, low integer, close integer,
			trades integer, quantity bigint, volume bigint)
		GROUP BY ticker
		ON CONFLICT (ticker, date) DO UPDATE SET minutes = excluded.minutes, opens = excluded.opens, highs = excluded.highs,
			lows = excluded.lows, closes = excluded.closes, trades = excluded.trades, quantities = excluded.quantities,
			volumes = excluded.volumes`, day, encoded).Error
	if err != nil {
		return fmt.Errorf("save intraday bars: %w", err)
	}
	if !complete {
		return nil
	}
	return tx.Exec(`INSERT INTO b3_file_sessions (file, date, records, versions) VALUES (?, ?, ?, 1)
		ON CONFLICT (file, date) DO UPDATE SET records = excluded.records, imported_at = now()`,
		string(market.TradeFile), day, len(days)).Error
}

// SaveProvisional implements market.Writer.
func (MarketRepository) SaveProvisional(ctx context.Context, days []market.IntradayDay) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	for _, d := range days {
		if len(d.Bars) == 0 {
			continue
		}
		encoded, err := encodeCandles([]market.IntradayDay{d})
		if err != nil {
			return err
		}
		err = tx.Exec(`INSERT INTO provisional_bars (ticker, date, minutes, opens, highs, lows, closes)
			SELECT a.ticker, ?::date, array_agg(minute ORDER BY minute), array_agg(open ORDER BY minute), array_agg(high ORDER BY minute),
				array_agg(low ORDER BY minute), array_agg(close ORDER BY minute)
			FROM json_to_recordset(?::json) AS r(ticker text, minute smallint, open integer, high integer, low integer, close integer)
			JOIN assets a USING (ticker)
			GROUP BY a.ticker
			ON CONFLICT (ticker) DO UPDATE SET date = excluded.date, minutes = excluded.minutes, opens = excluded.opens,
				highs = excluded.highs, lows = excluded.lows, closes = excluded.closes, fetched_at = now()`,
			d.Bars[0].Start.Format(time.DateOnly), encoded).Error
		if err != nil {
			return fmt.Errorf("save provisional bars: %w", err)
		}
	}
	return nil
}

// IntradayBars implements market.Reader.
func (MarketRepository) IntradayBars(ctx context.Context, ticker string, to time.Time, sessions int) ([]market.IntradayBar, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []candleRow
	// Without trades, unnest fills their columns with nulls.
	err = tx.Raw(`SELECT d.date, d.provisional, c.minute, c.open, c.high, c.low, c.close,
			coalesce(c.trades, 0) AS trades, coalesce(c.quantity, 0) AS quantity, coalesce(c.volume, 0) AS volume
		FROM (
			SELECT date, minutes, opens, highs, lows, closes, trades, quantities, volumes, false AS provisional
			FROM intraday_bars WHERE ticker = @ticker AND date <= @to
			UNION ALL
			SELECT date, minutes, opens, highs, lows, closes, NULL, NULL, NULL, true
			FROM provisional_bars p WHERE ticker = @ticker AND date <= @to
				AND NOT EXISTS (SELECT 1 FROM intraday_bars b WHERE b.ticker = p.ticker AND b.date = p.date)
			ORDER BY date DESC LIMIT @sessions) d,
		unnest(d.minutes, d.opens, d.highs, d.lows, d.closes, d.trades, d.quantities, d.volumes)
			AS c(minute, open, high, low, close, trades, quantity, volume)
		ORDER BY d.date, c.minute`, map[string]any{"ticker": ticker, "to": to, "sessions": sessions}).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	bars := make([]market.IntradayBar, len(rows))
	for i, r := range rows {
		bars[i] = market.IntradayBar{Start: calendar.At(r.Date, r.Minute), Open: float64(r.Open) / 1000, High: float64(r.High) / 1000,
			Low: float64(r.Low) / 1000, Close: float64(r.Close) / 1000, Trades: r.Trades, Quantity: r.Quantity, Volume: float64(r.Volume) / 1000,
			Provisional: r.Provisional}
	}
	return bars, nil
}
