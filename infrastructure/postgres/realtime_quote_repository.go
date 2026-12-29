package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// RealtimeQuoteRepository implements realtime.QuoteSink and realtime.Quotes.
type RealtimeQuoteRepository struct{}

var (
	_ realtime.QuoteSink = RealtimeQuoteRepository{}
	_ realtime.Quotes    = RealtimeQuoteRepository{}
)

// pushTimeout bounds the statements of a push, so that a slow database
// answers busy instead of holding the collector.
const pushTimeout = "5s"

const quoteColumns = "ticker, last, bid, ask, open, high, low, previous_close, volume, trades, traded_at, quoted_at, fresh_for"

type quoteRow struct {
	Ticker        string     `json:"ticker"`
	Last          *float64   `json:"last"`
	Bid           *float64   `json:"bid"`
	Ask           *float64   `json:"ask"`
	Open          *float64   `json:"open"`
	High          *float64   `json:"high"`
	Low           *float64   `json:"low"`
	PreviousClose *float64   `json:"previous_close"`
	Volume        *float64   `json:"volume"`
	Trades        *int64     `json:"trades"`
	TradedAt      *time.Time `json:"traded_at"`
	QuotedAt      time.Time  `json:"quoted_at"`
	// FreshFor is in seconds, nil for realtime.Fresh.
	FreshFor *int `json:"fresh_for"`
}

func (r quoteRow) toDomain() realtime.Quote {
	q := realtime.Quote{Ticker: r.Ticker, Last: r.Last, Bid: r.Bid, Ask: r.Ask, Open: r.Open, High: r.High, Low: r.Low,
		PreviousClose: r.PreviousClose, Volume: r.Volume, Trades: r.Trades, QuotedAt: r.QuotedAt.UTC()}
	if r.FreshFor != nil {
		q.FreshFor = time.Duration(*r.FreshFor) * time.Second
	}
	if r.TradedAt != nil {
		q.TradedAt = new(r.TradedAt.UTC())
	}
	return q
}

// Save implements realtime.QuoteSink in one statement, after a lock on the
// user, so that two pushes of a user never fight over the same rows.
func (RealtimeQuoteRepository) Save(ctx context.Context, tenant, user uuid.UUID, quotes []realtime.Quote, received time.Time) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	rows := make([]quoteRow, len(quotes))
	for i, q := range quotes {
		rows[i] = quoteRow{q.Ticker, q.Last, q.Bid, q.Ask, q.Open, q.High, q.Low, q.PreviousClose, q.Volume, q.Trades, q.TradedAt, q.QuotedAt.UTC(), nil}
		if q.FreshFor > 0 {
			rows[i].FreshFor = new(int(q.FreshFor / time.Second))
		}
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if err := tx.Exec("SELECT set_config('statement_timeout', ?, true)", pushTimeout).Error; err != nil {
		return fmt.Errorf("bound the push: %w", err)
	}
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?::text, 0))", "realtime quotes "+user.String()).Error; err != nil {
		return busy("lock the quotes of the user", err)
	}
	set := `last = excluded.last, bid = excluded.bid, ask = excluded.ask, open = excluded.open, high = excluded.high, low = excluded.low,
		previous_close = excluded.previous_close, volume = excluded.volume, trades = excluded.trades, traded_at = excluded.traded_at,
		quoted_at = excluded.quoted_at, fresh_for = excluded.fresh_for, received_at = excluded.received_at`
	err = tx.Exec(`WITH q AS (
			SELECT * FROM json_to_recordset(?::json) AS b(ticker text, last float8, bid float8, ask float8, open float8, high float8,
				low float8, previous_close float8, volume float8, trades bigint, traded_at timestamptz, quoted_at timestamptz, fresh_for integer)
		), latest AS (
			INSERT INTO realtime_quotes (tenant_id, user_id, source, received_at, `+quoteColumns+`)
			SELECT ?, ?, ?, ?, `+quoteColumns+` FROM q
			ON CONFLICT (tenant_id, user_id, ticker) DO UPDATE SET `+set+`
			WHERE realtime_quotes.quoted_at < excluded.quoted_at
		)
		INSERT INTO realtime_quote_minutes (tenant_id, user_id, source, received_at, minute, `+quoteColumns+`)
		SELECT ?, ?, ?, ?, date_trunc('minute', q.quoted_at), q.ticker, q.last, q.bid, q.ask, q.open, q.high, q.low, q.previous_close,
			q.volume, q.trades, q.traded_at, q.quoted_at, q.fresh_for
		FROM q LEFT JOIN realtime_quotes p ON p.user_id = ? AND p.ticker = q.ticker
		-- The statement reads realtime_quotes as it was before it: a minute is
		-- kept only when a price changed, not for each resend of the same.
		WHERE p.ticker IS NULL OR p.quoted_at < q.quoted_at AND (q.last, q.bid, q.ask, q.open, q.high, q.low, q.previous_close,
			q.volume, q.trades, q.traded_at) IS DISTINCT FROM (p.last, p.bid, p.ask, p.open, p.high, p.low, p.previous_close, p.volume,
			p.trades, p.traded_at)
		ON CONFLICT (tenant_id, user_id, ticker, minute) DO UPDATE SET `+set+`
		WHERE realtime_quote_minutes.quoted_at < excluded.quoted_at`,
		string(encoded), tenant, user, realtime.Profit, received, tenant, user, realtime.Profit, received, user).Error
	if err != nil {
		return busy("save realtime quotes", err)
	}
	return nil
}

// busy marks the errors of a slow or contended database, which a collector
// may try again.
func busy(doing string, err error) error {
	var pgErr *pgconn.PgError
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &pgErr) && (pgErr.Code == "57014" || pgErr.Code == "55P03" || pgErr.Code == "40P01") {
		return fmt.Errorf("%s: %w: %w", doing, realtime.ErrBusy, err)
	}
	return fmt.Errorf("%s: %w", doing, err)
}

// Latest implements realtime.Quotes.
func (RealtimeQuoteRepository) Latest(ctx context.Context, user uuid.UUID, tickers []string) (map[string]realtime.Quote, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]realtime.Quote{}
	if len(tickers) == 0 {
		return out, nil
	}
	var rows []quoteRow
	list := tickerList(tickers)
	if err := tx.Raw("SELECT "+quoteColumns+" FROM realtime_quotes WHERE user_id = ? AND ticker IN (SELECT json_array_elements_text(?::json)) LIMIT ?",
		user, *list, len(tickers)).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read realtime quotes: %w", err)
	}
	for _, r := range rows {
		out[r.Ticker] = r.toDomain()
	}
	return out, nil
}

// Family implements realtime.Quotes.
func (RealtimeQuoteRepository) Family(ctx context.Context, user uuid.UUID, root string, since time.Time, limit int) ([]realtime.Quote, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []quoteRow
	// left() rather than LIKE, so that no character of the root is a pattern.
	if err := tx.Raw(`SELECT `+quoteColumns+` FROM realtime_quotes
		WHERE user_id = ? AND left(ticker, ?) = ? AND quoted_at >= ? ORDER BY ticker COLLATE "C" LIMIT ?`,
		user, len(root), root, since, limit).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read realtime quotes of a root: %w", err)
	}
	out := make([]realtime.Quote, len(rows))
	for i, r := range rows {
		out[i] = r.toDomain()
	}
	return out, nil
}

// SpreadStats implements realtime.Quotes.
func (RealtimeQuoteRepository) SpreadStats(ctx context.Context, user uuid.UUID, root string, from time.Time, limit int) ([]realtime.SpreadStat, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Ticker    string
		Minutes   int
		BothSides int
		Median    *float64
		P90       *float64
	}
	const both = "bid > 0 AND ask >= bid"
	if err := tx.Raw(`SELECT ticker, count(*) AS minutes, count(*) FILTER (WHERE `+both+`) AS both_sides,
			percentile_cont(0.5) WITHIN GROUP (ORDER BY (ask - bid) / ((ask + bid) / 2)) FILTER (WHERE `+both+`) AS median,
			percentile_cont(0.9) WITHIN GROUP (ORDER BY (ask - bid) / ((ask + bid) / 2)) FILTER (WHERE `+both+`) AS p90
		FROM realtime_quote_minutes
		WHERE user_id = ? AND left(ticker, ?) = ? AND minute >= date_trunc('minute', ?::timestamptz)
		GROUP BY ticker HAVING count(*) FILTER (WHERE `+both+`) > 0
		ORDER BY ticker COLLATE "C" LIMIT ?`, user, len(root), root, from, limit).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("measure realtime spreads: %w", err)
	}
	out := make([]realtime.SpreadStat, len(rows))
	for i, r := range rows {
		out[i] = realtime.SpreadStat{Ticker: r.Ticker, Minutes: r.Minutes, BothSides: r.BothSides, Median: r.Median, P90: r.P90}
	}
	return out, nil
}

// History implements realtime.Quotes.
func (RealtimeQuoteRepository) History(ctx context.Context, user uuid.UUID, ticker string, from time.Time, limit int) ([]realtime.Quote, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []quoteRow
	if err := tx.Raw(`SELECT `+quoteColumns+` FROM (
			SELECT minute, `+quoteColumns+` FROM realtime_quote_minutes
			WHERE user_id = ? AND ticker = ? AND minute >= date_trunc('minute', ?::timestamptz) ORDER BY minute DESC LIMIT ?) newest
		ORDER BY minute`, user, ticker, from, limit).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read realtime quote history: %w", err)
	}
	out := make([]realtime.Quote, len(rows))
	for i, r := range rows {
		out[i] = r.toDomain()
	}
	return out, nil
}

// Count implements realtime.Quotes.
func (RealtimeQuoteRepository) Count(ctx context.Context, user uuid.UUID) (int, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return 0, err
	}
	var n int
	if err := tx.Raw("SELECT count(*) FROM realtime_quotes WHERE user_id = ?", user).Scan(&n).Error; err != nil {
		return 0, fmt.Errorf("count realtime quotes: %w", err)
	}
	return n, nil
}

// Prune implements realtime.Quotes.
func (RealtimeQuoteRepository) Prune(ctx context.Context, user uuid.UUID, before time.Time) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	if err := tx.Exec("DELETE FROM realtime_quote_minutes WHERE user_id = ? AND minute < date_trunc('minute', ?::timestamptz)", user, before).Error; err != nil {
		return busy("prune realtime quote history", err)
	}
	if err := tx.Exec("DELETE FROM realtime_quotes WHERE user_id = ? AND quoted_at < ?", user, before).Error; err != nil {
		return busy("prune realtime quotes", err)
	}
	return nil
}
