package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// SignalRepository implements chart.Signals and the reads of the scan.
type SignalRepository struct{}

var _ chart.Signals = SignalRepository{}

// listedSessions is how many sessions the traded value of a listed signal is
// averaged over.
const listedSessions = 21

// Liquid returns the stocks traded in the session whose average traded value
// over the last sessions up to it is at least the minimum. Funds are left out.
func (SignalRepository) Liquid(ctx context.Context, date time.Time, sessions int, minimum float64) ([]string, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var tickers []string
	err = tx.Raw(`SELECT b.ticker FROM daily_bars b JOIN assets a USING (ticker)
		WHERE b.date = ? AND a.kind = 'stock'
			AND (SELECT avg(volume) FROM (SELECT volume FROM daily_bars v WHERE v.ticker = b.ticker AND v.date <= b.date
				ORDER BY v.date DESC LIMIT ?) last) >= ?
		ORDER BY b.ticker`, date, sessions, minimum).Scan(&tickers).Error
	if err != nil {
		return nil, fmt.Errorf("read liquid shares: %w", err)
	}
	return tickers, nil
}

type signalRow struct {
	Ticker      string   `json:"ticker"`
	Setup       string   `json:"setup"`
	Direction   string   `json:"direction"`
	Date        isoDate  `json:"date" gorm:"-"`
	Level       *float64 `json:"level"`
	Status      *string  `json:"status"`
	ConfirmedOn *isoDate `json:"confirmed_on" gorm:"-"`
	LineFrom    *isoDate `json:"line_from" gorm:"-"`
	LineFromRSI *float64 `json:"line_from_rsi" gorm:"column:line_from_rsi"`
	LineToRSI   *float64 `json:"line_to_rsi" gorm:"column:line_to_rsi"`
}

func newSignalRow(s chart.Signal) signalRow {
	r := signalRow{Ticker: s.Ticker, Setup: string(s.Setup.Name), Direction: string(s.Setup.Direction), Date: isoDate(s.Setup.Date),
		Level: s.Setup.Level}
	if s.Setup.Status != "" {
		r.Status = new(string(s.Setup.Status))
	}
	if s.Setup.ConfirmedOn != nil {
		r.ConfirmedOn = new(isoDate(*s.Setup.ConfirmedOn))
	}
	if l := s.Setup.Line; l != nil {
		r.LineFrom, r.LineFromRSI, r.LineToRSI = new(isoDate(l.From.Date)), &l.From.Price, &l.To.Price
	}
	return r
}

// readSignal is a row as PostgreSQL returns it.
type readSignal struct {
	Ticker      string
	Setup       string
	Direction   string
	Date        time.Time
	Level       *float64
	Status      *string
	ConfirmedOn *time.Time
	LineFrom    *time.Time
	LineFromRSI *float64 `gorm:"column:line_from_rsi"`
	LineToRSI   *float64 `gorm:"column:line_to_rsi"`
	Inserted    bool
	Name        string
	Close       float64
	Liquidity   float64
	Total       int
	Watched     bool
}

func (r readSignal) toDomain() chart.Signal {
	s := chart.Signal{Ticker: r.Ticker, Setup: chart.Setup{Name: chart.SetupName(r.Setup), Direction: chart.Direction(r.Direction),
		Date: r.Date, Level: r.Level, ConfirmedOn: r.ConfirmedOn}}
	if r.Status != nil {
		s.Setup.Status = chart.SetupStatus(*r.Status)
	}
	if r.LineFrom != nil && r.LineFromRSI != nil && r.LineToRSI != nil {
		s.Setup.Line = &chart.Line{From: chart.Point{Date: *r.LineFrom, Price: *r.LineFromRSI}, To: chart.Point{Date: r.Date, Price: *r.LineToRSI}}
	}
	return s
}

// Save implements chart.Signals. A known signal changes only its status and
// confirmation, which is all a later session can change.
func (SignalRepository) Save(ctx context.Context, signals []chart.Signal) ([]chart.Saved, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]signalRow, len(signals))
	for i, s := range signals {
		rows[i] = newSignalRow(s)
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	var changed []readSignal
	// xmax is zero for a row that the statement inserted.
	err = tx.Raw(`INSERT INTO chart_signals AS s (ticker, setup, direction, date, level, status, confirmed_on, line_from, line_from_rsi, line_to_rsi)
		SELECT * FROM json_to_recordset(?::json) AS r(ticker text, setup text, direction text, date date, level double precision,
			status text, confirmed_on date, line_from date, line_from_rsi double precision, line_to_rsi double precision)
		ON CONFLICT (ticker, setup, direction, date) DO UPDATE
		SET status = excluded.status, confirmed_on = excluded.confirmed_on, updated_at = now()
		WHERE s.status IS DISTINCT FROM excluded.status OR s.confirmed_on IS DISTINCT FROM excluded.confirmed_on
		RETURNING s.ticker, s.setup, s.direction, s.date, s.level, s.status, s.confirmed_on, s.line_from, s.line_from_rsi, s.line_to_rsi,
			xmax = 0 AS inserted`, string(encoded)).Scan(&changed).Error
	if err != nil {
		return nil, fmt.Errorf("save signals: %w", err)
	}
	out := make([]chart.Saved, len(changed))
	for i, r := range changed {
		out[i] = chart.Saved{Signal: r.toDomain(), New: r.Inserted}
	}
	return out, nil
}

// tickerList is a JSON array of tickers, or NULL for no filter.
func tickerList(tickers []string) *string {
	if tickers == nil {
		return nil
	}
	encoded, _ := json.Marshal(tickers) // strings always encode
	return new(string(encoded))
}

// Session returns the signals of some shares that a session found or
// confirmed, by ticker, setup and direction.
func (SignalRepository) Session(ctx context.Context, date time.Time, tickers []string) ([]chart.Signal, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	if tickers == nil {
		tickers = []string{}
	}
	encoded, err := json.Marshal(tickers)
	if err != nil {
		return nil, err
	}
	var rows []readSignal
	err = tx.Raw(`SELECT * FROM chart_signals
		WHERE ticker IN (SELECT json_array_elements_text(?::json)) AND (date = ? OR confirmed_on = ?)
		ORDER BY ticker, setup, direction, date`, string(encoded), date, date).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read signals of a session: %w", err)
	}
	out := make([]chart.Signal, len(rows))
	for i, r := range rows {
		out[i] = r.toDomain()
	}
	return out, nil
}

// List implements chart.Signals.
func (SignalRepository) List(ctx context.Context, f chart.SignalFilter) ([]chart.ListedSignal, int, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, 0, err
	}
	tickers, first := tickerList(f.Tickers), tickerList(append([]string{}, f.First...))
	// Only stocks are listed; with Top, the most traded of them over the last
	// sessions of the latest day of prices, and the first ones whatever.
	const where = `s.date >= ? AND (? = '' OR s.direction = ?) AND (? = '' OR s.status = ?) AND (? = '' OR s.setup = ?)
		AND (?::json IS NULL OR s.ticker IN (SELECT json_array_elements_text(?::json)))
		AND a.kind = 'stock'
		AND (?::int = 0 OR s.ticker IN (SELECT json_array_elements_text(?::json)) OR s.ticker IN (
			SELECT b.ticker FROM daily_bars b JOIN assets t USING (ticker)
			WHERE t.kind = 'stock' AND b.date = (SELECT max(date) FROM daily_bars)
			ORDER BY (SELECT avg(volume) FROM (SELECT volume FROM daily_bars v WHERE v.ticker = b.ticker ORDER BY v.date DESC LIMIT ?) x)
				DESC NULLS LAST, b.ticker
			LIMIT ?))`
	args := []any{f.Since, string(f.Direction), string(f.Direction), string(f.Status), string(f.Status), string(f.Setup), string(f.Setup),
		tickers, tickers, f.Top, *first, listedSessions, f.Top}
	var rows []readSignal
	err = tx.Raw(`SELECT s.*, a.name, last.close, liquidity.value AS liquidity, count(*) OVER () AS total,
			s.ticker IN (SELECT json_array_elements_text(?::json)) AS watched
		FROM chart_signals s
		JOIN assets a USING (ticker)
		CROSS JOIN LATERAL (SELECT close FROM daily_bars b WHERE b.ticker = s.ticker ORDER BY date DESC LIMIT 1) last
		CROSS JOIN LATERAL (SELECT avg(volume) AS value FROM (
			SELECT volume FROM daily_bars b WHERE b.ticker = s.ticker ORDER BY date DESC LIMIT ?) v) liquidity
		WHERE `+where+`
		ORDER BY watched DESC, s.date DESC, s.ticker, s.setup, s.direction
		LIMIT ? OFFSET ?`, append(append([]any{*first, listedSessions}, args...), f.Limit, f.Offset)...).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list signals: %w", err)
	}
	out := make([]chart.ListedSignal, len(rows))
	total := 0
	for i, r := range rows {
		out[i] = chart.ListedSignal{Signal: r.toDomain(), Name: r.Name, Close: r.Close, Liquidity: r.Liquidity, Watched: r.Watched}
		total = r.Total
	}
	if len(rows) == 0 && f.Offset > 0 {
		err = tx.Raw(`SELECT count(*) FROM chart_signals s JOIN assets a USING (ticker) WHERE `+where, args...).Scan(&total).Error
	}
	return out, total, err
}
