package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// rateAge is how old a risk-free rate may be. Holidays are far shorter.
const rateAge = 14

// MarketRepository implements market.Writer and market.Reader.
type MarketRepository struct{}

var (
	_ market.Writer = MarketRepository{}
	_ market.Reader = MarketRepository{}
)

// isoDate is a date without time in JSON and in SQL.
type isoDate time.Time

// MarshalJSON implements json.Marshaler.
func (d isoDate) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Time(d).Format(time.DateOnly))
}

type barRow struct {
	Ticker       string
	ISIN         string `gorm:"column:isin"`
	Name         string
	Class        string
	Kind         string
	Date         time.Time
	Open         float64
	High         float64
	Low          float64
	Close        float64
	Average      float64
	Trades       int
	Quantity     int64
	Volume       float64
	Volatility   *float64
	Distribution int
	// Change and Closes are read only by lists. Closes is a JSON array.
	Change *float64
	Closes *string
}

func (r barRow) toDomain() market.AssetBar {
	bar := market.AssetBar{
		Asset:   market.Asset{Ticker: r.Ticker, ISIN: r.ISIN, Name: r.Name, Class: r.Class, Kind: market.AssetKind(r.Kind)},
		Bar:     chart.Bar{Date: r.Date, Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Volume: r.Volume, Distribution: r.Distribution},
		Average: r.Average, Trades: r.Trades, Quantity: r.Quantity, Volatility: r.Volatility, Change: r.Change,
	}
	if r.Closes != nil {
		// Written by PostgreSQL from numbers, so it always parses.
		_ = json.Unmarshal([]byte(*r.Closes), &bar.Closes)
	}
	return bar
}

type optionRow struct {
	Ticker     string    `json:"ticker"`
	Expiry     time.Time `json:"-"`
	ExpiryText isoDate   `json:"expiry" gorm:"-"`
	Date       time.Time `json:"-"`
	Underlying string    `json:"underlying"`
	Kind       string    `json:"kind"`
	Style      string    `json:"style"`
	Strike     float64   `json:"strike"`
	Open       float64   `json:"open"`
	High       float64   `json:"high"`
	Low        float64   `json:"low"`
	Close      float64   `json:"close"`
	Bid        *float64  `json:"bid"`
	Ask        *float64  `json:"ask"`
	Trades     int       `json:"trades"`
	Quantity   int64     `json:"quantity"`
	Volume     float64   `json:"volume"`
	Spot       float64   `json:"-"`
	Volatility *float64  `json:"volatility"`
	// Selic is the last rate known on the day, from which the Greeks follow.
	Selic               *float64 `json:"-"`
	OpenInterest        *int64   `json:"-"`
	ReferencePremium    *float64 `json:"-"`
	ReferenceVolatility *float64 `json:"-"`
}

func newOptionRow(o market.OptionQuote) optionRow {
	row := optionRow{
		Ticker: o.Ticker, ExpiryText: isoDate(o.Expiry), Underlying: o.Underlying, Kind: string(o.Kind), Style: string(o.Style),
		Strike: o.Strike, Open: o.Open, High: o.High, Low: o.Low, Close: o.Close, Bid: o.Bid, Ask: o.Ask,
		Trades: o.Trades, Quantity: o.Quantity, Volume: o.Volume,
	}
	if v := o.Valuation; v != nil {
		row.Volatility = &v.Volatility
	}
	return row
}

func (r optionRow) toDomain() market.OptionQuote {
	o := market.OptionQuote{
		Ticker: r.Ticker, Expiry: r.Expiry, Date: r.Date, Underlying: r.Underlying, Kind: pricing.Kind(r.Kind), Style: market.Style(r.Style),
		Strike: r.Strike, Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Bid: r.Bid, Ask: r.Ask,
		Trades: r.Trades, Quantity: r.Quantity, Volume: r.Volume, Spot: r.Spot,
		OpenInterest: r.OpenInterest, ReferencePremium: r.ReferencePremium, ReferenceVolatility: r.ReferenceVolatility,
	}
	// Every imported session had a rate, so a missing one leaves no Greeks.
	if r.Volatility != nil && r.Selic != nil {
		o.Valuation = new(market.NewValuation(o, *r.Volatility, *r.Selic))
	}
	return o
}

// execJSON runs a statement whose first parameter is a list of rows. One
// parameter for thousands of rows is faster than one per value.
func execJSON(ctx context.Context, query string, rows any, more ...any) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return tx.Exec(query, append([]any{string(encoded)}, more...)...).Error
}

// SaveDay implements market.Writer.
func (MarketRepository) SaveDay(ctx context.Context, day market.Day) error {
	type assetRow struct {
		Ticker       string   `json:"ticker"`
		ISIN         string   `json:"isin"`
		Name         string   `json:"name"`
		Class        string   `json:"class"`
		Kind         string   `json:"kind"`
		Open         float64  `json:"open"`
		High         float64  `json:"high"`
		Low          float64  `json:"low"`
		Close        float64  `json:"close"`
		Average      float64  `json:"average"`
		Trades       int      `json:"trades"`
		Quantity     int64    `json:"quantity"`
		Volume       float64  `json:"volume"`
		Volatility   *float64 `json:"volatility"`
		Distribution int      `json:"distribution"`
	}
	assets := make([]assetRow, len(day.Assets))
	for i, a := range day.Assets {
		assets[i] = assetRow{a.Ticker, a.ISIN, a.Name, a.Class, string(a.Kind), a.Open, a.High, a.Low, a.Close,
			a.Average, a.Trades, a.Quantity, a.Volume, a.Volatility, a.Distribution}
	}
	options := make([]optionRow, len(day.Options))
	for i, o := range day.Options {
		options[i] = newOptionRow(o)
	}
	date := day.Date.Format(time.DateOnly)
	// An older day must not bring back an old name.
	err := execJSON(ctx, `INSERT INTO assets (ticker, isin, name, class, kind)
		SELECT * FROM json_to_recordset(?::json) AS r(ticker text, isin text, name text, class text, kind text)
		ON CONFLICT (ticker) DO UPDATE
		SET isin = excluded.isin, name = excluded.name, class = excluded.class, kind = excluded.kind, updated_at = now()
		WHERE NOT EXISTS (SELECT 1 FROM daily_bars b WHERE b.ticker = excluded.ticker AND b.date > ?::date)`, assets, date)
	if err != nil {
		return fmt.Errorf("save assets: %w", err)
	}
	err = execJSON(ctx, `INSERT INTO daily_bars (ticker, date, open, high, low, close, average, trades, quantity, volume, volatility, distribution)
		SELECT ticker, date, open, high, low, close, average, trades, quantity, volume, volatility, distribution
		FROM json_to_recordset(?::json) AS r(ticker text, open float8, high float8, low float8, close float8, average float8,
			trades int, quantity bigint, volume float8, volatility float8, distribution int), (SELECT ?::date AS date) d
		ON CONFLICT (ticker, date) DO UPDATE SET open = excluded.open, high = excluded.high, low = excluded.low, close = excluded.close,
			average = excluded.average, trades = excluded.trades, quantity = excluded.quantity, volume = excluded.volume,
			volatility = excluded.volatility, distribution = excluded.distribution`, assets, date)
	if err != nil {
		return fmt.Errorf("save bars: %w", err)
	}
	// An older day must not bring back an old type or style.
	err = execJSON(ctx, `INSERT INTO options (ticker, expiry, underlying, kind, style, first_date, last_date)
		SELECT ticker, expiry, underlying, kind, style, d.date, d.date
		FROM json_to_recordset(?::json) AS r(ticker text, expiry date, underlying text, kind text, style text), (SELECT ?::date AS date) d
		ON CONFLICT (ticker, expiry) DO UPDATE SET
			underlying = CASE WHEN excluded.last_date >= options.last_date THEN excluded.underlying ELSE options.underlying END,
			kind = CASE WHEN excluded.last_date >= options.last_date THEN excluded.kind ELSE options.kind END,
			style = CASE WHEN excluded.last_date >= options.last_date THEN excluded.style ELSE options.style END,
			first_date = least(options.first_date, excluded.first_date),
			last_date = greatest(options.last_date, excluded.last_date)`, options, date)
	if err != nil {
		return fmt.Errorf("save options: %w", err)
	}
	// Prices are stored in units of 0.0001. See the migration compact_option_prices.
	err = execJSON(ctx, `INSERT INTO option_prices (option_id, date, strike, open, high, low, close, bid, ask,
			quantity, volume, volatility, trades)
		SELECT o.id, d.date, round(r.strike * 10000), round(r.open * 10000), round(r.high * 10000), round(r.low * 10000),
			round(r.close * 10000), round(r.bid * 10000), round(r.ask * 10000), r.quantity, round(r.volume * 10000),
			r.volatility, r.trades
		FROM json_to_recordset(?::json) AS r(ticker text, expiry date, strike float8, open float8, high float8, low float8,
			close float8, bid float8, ask float8, trades int, quantity bigint, volume float8, volatility float8)
		JOIN options o ON o.ticker = r.ticker AND o.expiry = r.expiry, (SELECT ?::date AS date) d
		ON CONFLICT (option_id, date) DO UPDATE SET strike = excluded.strike, open = excluded.open, high = excluded.high,
			low = excluded.low, close = excluded.close, bid = excluded.bid, ask = excluded.ask, quantity = excluded.quantity,
			volume = excluded.volume, volatility = excluded.volatility, trades = excluded.trades`, options, date)
	if err != nil {
		return fmt.Errorf("save option prices: %w", err)
	}
	return nil
}

// SaveReferences implements market.Writer. PE names the expiry of each
// option. PR does not, so a ticker means the option alive on the date with the
// nearest expiry, because B3 reuses tickers after expiry. A row without trades
// takes the strike of PE, or else the nearest one known.
func (MarketRepository) SaveReferences(ctx context.Context, file market.ReferenceFile, date time.Time, refs []market.OptionReference,
	versions int) (int, error) {
	type referenceRow struct {
		Ticker              string   `json:"ticker"`
		Expiry              *isoDate `json:"expiry"`
		Strike              *float64 `json:"strike"`
		OpenInterest        *int64   `json:"open_interest"`
		Bid                 *float64 `json:"bid"`
		Ask                 *float64 `json:"ask"`
		ReferencePremium    *float64 `json:"reference_premium"`
		ReferenceVolatility *float64 `json:"reference_volatility"`
	}
	rows := make([]referenceRow, len(refs))
	for i, r := range refs {
		rows[i] = referenceRow{Ticker: r.Ticker, OpenInterest: r.OpenInterest, Bid: r.Bid, Ask: r.Ask,
			ReferencePremium: r.ReferencePremium, ReferenceVolatility: r.ReferenceVolatility}
		if !r.Expiry.IsZero() {
			rows[i].Expiry = new(isoDate(r.Expiry))
		}
		if r.Strike > 0 {
			rows[i].Strike = &r.Strike
		}
	}
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return 0, err
	}
	day := date.Format(time.DateOnly)
	// Prices are stored in units of 0.0001. See the migration compact_option_prices.
	saved := tx.Exec(`WITH r AS (
			SELECT * FROM json_to_recordset(?::json) AS r(ticker text, expiry date, strike float8, open_interest bigint,
				bid float8, ask float8, reference_premium float8, reference_volatility float8)),
		matched AS (
			SELECT o.id AS option_id, r.* FROM r
			JOIN LATERAL (SELECT id FROM options o
				WHERE o.ticker = r.ticker AND (o.expiry = r.expiry OR r.expiry IS NULL AND o.expiry >= ?::date)
				ORDER BY o.expiry LIMIT 1) o ON true)
		INSERT INTO option_prices (option_id, date, strike, open_interest, bid, ask, reference_premium, reference_volatility)
		SELECT m.option_id, ?::date,
			coalesce(round(m.strike * 10000), (SELECT p.strike FROM option_prices p WHERE p.option_id = m.option_id
				ORDER BY abs(p.date - ?::date), p.date DESC LIMIT 1)),
			m.open_interest, round(m.bid * 10000), round(m.ask * 10000), round(m.reference_premium * 10000), m.reference_volatility
		FROM matched m
		ON CONFLICT (option_id, date) DO UPDATE SET
			open_interest = coalesce(excluded.open_interest, option_prices.open_interest),
			bid = coalesce(option_prices.bid, excluded.bid),
			ask = coalesce(option_prices.ask, excluded.ask),
			reference_premium = coalesce(excluded.reference_premium, option_prices.reference_premium),
			reference_volatility = coalesce(excluded.reference_volatility, option_prices.reference_volatility)`,
		string(encoded), day, day, day)
	if saved.Error != nil {
		return 0, fmt.Errorf("save %s: %w", file, saved.Error)
	}
	err = tx.Exec(`INSERT INTO b3_file_sessions (file, date, records, versions) VALUES (?, ?, ?, ?)
		ON CONFLICT (file, date) DO UPDATE SET records = excluded.records, versions = excluded.versions, imported_at = now()`,
		string(file), day, saved.RowsAffected, versions).Error
	return int(saved.RowsAffected), err
}

// FileSessionsSince implements market.Writer.
func (MarketRepository) FileSessionsSince(ctx context.Context, file market.ReferenceFile, from time.Time) ([]time.Time, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var dates []time.Time
	return dates, tx.Raw("SELECT date FROM b3_file_sessions WHERE file = ? AND date >= ? ORDER BY date", string(file), from).Scan(&dates).Error
}

// SaveRates implements market.Writer.
func (MarketRepository) SaveRates(ctx context.Context, rates []market.Rate) error {
	type rateRow struct {
		Date  isoDate  `json:"date"`
		Selic float64  `json:"selic"`
		CDI   *float64 `json:"cdi"`
	}
	rows := make([]rateRow, len(rates))
	for i, r := range rates {
		rows[i] = rateRow{isoDate(r.Date), r.Selic, r.CDI}
	}
	err := execJSON(ctx, `INSERT INTO risk_free_rates (date, selic, cdi)
		SELECT * FROM json_to_recordset(?::json) AS r(date date, selic float8, cdi float8)
		ON CONFLICT (date) DO UPDATE SET selic = excluded.selic, cdi = coalesce(excluded.cdi, risk_free_rates.cdi)`, rows)
	if err != nil {
		return fmt.Errorf("save rates: %w", err)
	}
	return nil
}

// SaveQuotes implements market.Writer.
func (MarketRepository) SaveQuotes(ctx context.Context, quotes []market.DelayedQuote) error {
	type quoteRow struct {
		Ticker    string    `json:"ticker"`
		Price     float64   `json:"price"`
		Open      float64   `json:"open"`
		High      float64   `json:"high"`
		Low       float64   `json:"low"`
		Change    float64   `json:"change"`
		FetchedAt time.Time `json:"fetched_at"`
	}
	rows := make([]quoteRow, len(quotes))
	for i, q := range quotes {
		rows[i] = quoteRow(q)
	}
	err := execJSON(ctx, `INSERT INTO delayed_quotes (ticker, price, open, high, low, change, fetched_at)
		SELECT r.* FROM json_to_recordset(?::json) AS r(ticker text, price float8, open float8, high float8, low float8,
			change float8, fetched_at timestamptz)
		JOIN assets USING (ticker)
		ON CONFLICT (ticker) DO UPDATE SET price = excluded.price, open = excluded.open, high = excluded.high, low = excluded.low,
			change = excluded.change, fetched_at = excluded.fetched_at`, rows)
	if err != nil {
		return fmt.Errorf("save quotes: %w", err)
	}
	err = execJSON(ctx, `INSERT INTO option_delayed_quotes (ticker, price, open, high, low, change, fetched_at)
		SELECT r.* FROM json_to_recordset(?::json) AS r(ticker text, price float8, open float8, high float8, low float8,
			change float8, fetched_at timestamptz)
		WHERE r.ticker IN (SELECT ticker FROM options) AND r.ticker NOT IN (SELECT ticker FROM assets)
		ON CONFLICT (ticker) DO UPDATE SET price = excluded.price, open = excluded.open, high = excluded.high, low = excluded.low,
			change = excluded.change, fetched_at = excluded.fetched_at`, rows)
	if err != nil {
		return fmt.Errorf("save option quotes: %w", err)
	}
	return nil
}

// DelayedQuotes returns the delayed quotes of assets and options by ticker,
// leaving out those without one.
func (MarketRepository) DelayedQuotes(ctx context.Context, tickers []string) (map[string]market.DelayedQuote, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Ticker                         string
		Price, Open, High, Low, Change float64
		FetchedAt                      time.Time
	}
	if len(tickers) == 0 {
		return map[string]market.DelayedQuote{}, nil
	}
	list := tickerList(tickers)
	if err := tx.Raw(`SELECT ticker, price, open, high, low, change, fetched_at FROM delayed_quotes
			WHERE ticker IN (SELECT json_array_elements_text(?::json))
		UNION ALL SELECT ticker, price, open, high, low, change, fetched_at FROM option_delayed_quotes
			WHERE ticker IN (SELECT json_array_elements_text(?::json))`, *list, *list).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read delayed quotes: %w", err)
	}
	out := make(map[string]market.DelayedQuote, len(rows))
	for _, r := range rows {
		out[r.Ticker] = market.DelayedQuote{Ticker: r.Ticker, Price: r.Price, Open: r.Open, High: r.High, Low: r.Low, Change: r.Change,
			FetchedAt: r.FetchedAt.UTC()}
	}
	return out, nil
}

// ListedOptions returns which of some tickers are options that expire on a
// day or later.
func (MarketRepository) ListedOptions(ctx context.Context, tickers []string, on time.Time) (map[string]bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	if len(tickers) == 0 {
		return out, nil
	}
	var found []string
	if err := tx.Raw(`SELECT DISTINCT ticker FROM options WHERE ticker IN (SELECT json_array_elements_text(?::json)) AND expiry >= ?`,
		*tickerList(tickers), on).Scan(&found).Error; err != nil {
		return nil, fmt.Errorf("read listed options: %w", err)
	}
	for _, t := range found {
		out[t] = true
	}
	return out, nil
}

// RateOn implements market.Writer.
func (MarketRepository) RateOn(ctx context.Context, date time.Time) (market.Rate, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return market.Rate{}, err
	}
	var rate struct {
		Date  time.Time
		Selic float64
		CDI   *float64 `gorm:"column:cdi"`
	}
	found := tx.Raw("SELECT date, selic, cdi FROM risk_free_rates WHERE date <= ? AND date >= ? ORDER BY date DESC LIMIT 1",
		date, date.AddDate(0, 0, -rateAge)).Scan(&rate)
	if found.Error == nil && found.RowsAffected == 0 {
		return market.Rate{}, market.ErrNoRate
	}
	return market.Rate(rate), found.Error
}

// OptionSessions returns the sessions of an asset from the first day of its
// options to the last, oldest first.
func (MarketRepository) OptionSessions(ctx context.Context, ticker string) ([]time.Time, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var dates []time.Time
	err = tx.Raw(`WITH listed AS (SELECT min(first_date) AS first, max(last_date) AS last FROM options WHERE underlying = ?)
		SELECT b.date FROM daily_bars b, listed WHERE b.ticker = ? AND b.date BETWEEN listed.first AND listed.last ORDER BY b.date`,
		ticker, ticker).Scan(&dates).Error
	if err != nil {
		return nil, fmt.Errorf("option sessions: %w", err)
	}
	return dates, nil
}

// SessionsSince implements market.Writer. A partial day counts as missing.
func (MarketRepository) SessionsSince(ctx context.Context, from time.Time) ([]time.Time, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var dates []time.Time
	// A day with less than a fifth of the usual assets of its year, or with
	// fewer than minSessionAssets, is a partial save, which the next import
	// completes. The floor finds a year that holds only partial days, whose
	// median is low too.
	return dates, tx.Raw(`WITH days AS (SELECT date, count(*) AS assets FROM daily_bars WHERE date >= ? GROUP BY date),
			usual AS (SELECT date_part('year', date) AS year, percentile_cont(0.5) WITHIN GROUP (ORDER BY assets) AS assets
				FROM days GROUP BY 1)
		SELECT d.date FROM days d JOIN usual u ON u.year = date_part('year', d.date)
		WHERE d.assets * 5 >= u.assets AND d.assets >= ?`, from, minSessionAssets).Scan(&dates).Error
}

// minSessionAssets is the fewest assets of a complete session. The fewest of
// the years checked had 840.
const minSessionAssets = 100

// lastBar joins each asset with its last bar.
const lastBar = `SELECT a.ticker, a.isin, a.name, a.class, a.kind, b.date, b.open, b.high, b.low, b.close, b.average,
		b.trades, b.quantity, b.volume, b.volatility, b.distribution
	FROM assets a
	CROSS JOIN LATERAL (SELECT * FROM daily_bars WHERE ticker = a.ticker ORDER BY date DESC LIMIT 1) b `

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// assetOrders are the only texts that enter the ORDER BY of Assets. They name
// columns of its result.
var assetOrders = map[market.AssetOrder]string{
	market.ByTicker:   "ticker",
	market.ByTurnover: "volume DESC, ticker",
	market.ByGain:     "change DESC NULLS LAST, ticker",
	market.ByLoss:     "change ASC NULLS LAST, ticker",
}

// lastCloses is the number of closes in a list of assets.
const lastCloses = 30

// Assets implements market.Reader.
func (MarketRepository) Assets(ctx context.Context, f market.AssetFilter) ([]market.AssetBar, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	order, ok := assetOrders[f.Order]
	if f.Order == "" {
		order, ok, f.Order = assetOrders[market.ByTicker], true, market.ByTicker
	}
	if !ok {
		return nil, fmt.Errorf("unknown order %q", f.Order)
	}
	search := likeEscaper.Replace(strings.ToUpper(f.Search))
	var rows []barRow
	// The closes are read only for the page, after it is chosen.
	err = tx.Raw(`SELECT page.*, closes.closes FROM (
			SELECT a.ticker, a.isin, a.name, a.class, a.kind, b.date, b.open, b.high, b.low, b.close, b.average,
				b.trades, b.quantity, b.volume, b.volatility, b.distribution, b.close / NULLIF(previous.close, 0) - 1 AS change
			FROM assets a
			CROSS JOIN LATERAL (SELECT * FROM daily_bars WHERE ticker = a.ticker ORDER BY date DESC LIMIT 1) b
			LEFT JOIN LATERAL (SELECT close FROM daily_bars WHERE ticker = a.ticker AND date < b.date ORDER BY date DESC LIMIT 1) previous ON true
			WHERE (? = '' OR a.kind = ?) AND (a.ticker LIKE ? OR upper(a.name) LIKE ?)
				AND (?::text = 'ticker' AND a.ticker > ? OR ?::text <> 'ticker' AND b.date = (SELECT max(date) FROM daily_bars))
			ORDER BY `+order+` LIMIT ? OFFSET ?) page
		CROSS JOIN LATERAL (SELECT array_to_json(array_agg(close ORDER BY date))::text AS closes FROM (
			SELECT date, close FROM daily_bars WHERE ticker = page.ticker ORDER BY date DESC LIMIT ?) last) closes
		ORDER BY `+order, f.Kind, f.Kind, search+"%", "%"+search+"%", string(f.Order), f.After, string(f.Order), f.Limit, f.Offset,
		lastCloses).Scan(&rows).Error
	return toBars(rows), err
}

func toBars(rows []barRow) []market.AssetBar {
	bars := make([]market.AssetBar, len(rows))
	for i, r := range rows {
		bars[i] = r.toDomain()
	}
	return bars
}

// Asset implements market.Reader.
func (MarketRepository) Asset(ctx context.Context, ticker string) (market.AssetBar, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return market.AssetBar{}, err
	}
	var row barRow
	found := tx.Raw(lastBar+"WHERE a.ticker = ?", ticker).Scan(&row)
	if found.Error == nil && found.RowsAffected == 0 {
		return market.AssetBar{}, market.ErrAssetNotFound
	}
	return row.toDomain(), found.Error
}

// Quote implements market.Reader.
func (MarketRepository) Quote(ctx context.Context, ticker string) (*market.DelayedQuote, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var quote market.DelayedQuote
	err = tx.Table("delayed_quotes").Where("ticker = ?", ticker).Take(&quote).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &quote, err
}

// Bars implements market.Reader.
func (MarketRepository) Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []barRow
	err = tx.Raw(`SELECT * FROM (
			SELECT b.*, a.isin, a.name, a.class, a.kind FROM daily_bars b JOIN assets a USING (ticker)
			WHERE b.ticker = ? AND b.date <= ? ORDER BY b.date DESC LIMIT ?) last
		ORDER BY date`, ticker, to, limit).Scan(&rows).Error
	return toBars(rows), err
}

// optionsOf returns the options of an asset that had a price on a date, so a
// day reads only its own options, however long the history. The date is a
// value, not a column, so that PostgreSQL can narrow the options by it.
func optionsOf(tx *gorm.DB, ticker string, date time.Time, expiry *time.Time) ([]market.OptionQuote, error) {
	var rows []optionRow
	err := tx.Raw(`SELECT * FROM option_quotes WHERE underlying = ? AND date = ? AND first_date <= ? AND last_date >= ?
		AND (?::date IS NULL OR expiry = ?) AND close IS NOT NULL ORDER BY expiry, strike, kind, ticker`, ticker, date, date, date, expiry, expiry).Scan(&rows).Error
	return toOptions(rows), err
}

// lastSession returns the last session of an asset, or false without one.
func lastSession(tx *gorm.DB, ticker string) (time.Time, bool, error) {
	var date *time.Time
	err := tx.Raw("SELECT max(date) FROM daily_bars WHERE ticker = ?", ticker).Scan(&date).Error
	if err != nil || date == nil {
		return time.Time{}, false, err
	}
	return *date, true, nil
}

// LastSession implements market.Reader.
func (MarketRepository) LastSession(ctx context.Context) (time.Time, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return time.Time{}, err
	}
	var date *time.Time
	if err := tx.Raw("SELECT max(date) FROM daily_bars").Scan(&date).Error; err != nil || date == nil {
		return time.Time{}, err
	}
	return *date, nil
}

// Expiries implements market.Reader.
func (MarketRepository) Expiries(ctx context.Context, ticker string) ([]time.Time, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	date, ok, err := lastSession(tx, ticker)
	if !ok {
		return nil, err
	}
	var dates []time.Time
	return dates, tx.Raw(`SELECT DISTINCT expiry FROM options o JOIN option_prices p ON p.option_id = o.id AND p.date = ?
		WHERE o.underlying = ? AND o.first_date <= ? AND o.last_date >= ? AND p.close IS NOT NULL ORDER BY expiry`, date, ticker, date, date).Scan(&dates).Error
}

// Chain implements market.Reader.
func (MarketRepository) Chain(ctx context.Context, ticker string, expiry time.Time) ([]market.OptionQuote, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	date, ok, err := lastSession(tx, ticker)
	if !ok {
		return nil, err
	}
	return optionsOf(tx, ticker, date, &expiry)
}

// OptionsOn implements market.Reader.
func (MarketRepository) OptionsOn(ctx context.Context, ticker string, date time.Time) ([]market.OptionQuote, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	return optionsOf(tx, ticker, date, nil)
}

func toOptions(rows []optionRow) []market.OptionQuote {
	options := make([]market.OptionQuote, len(rows))
	for i, r := range rows {
		options[i] = r.toDomain()
	}
	return options
}

// OptionCloses reads the closes of options of one expiry from a date on,
// oldest first, for the price history of a structure, with the strike of
// each session, which the exchange cuts on each ex-date.
func (MarketRepository) OptionCloses(ctx context.Context, expiry time.Time, tickers []string, from time.Time) ([]strategy.LegClose, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Ticker string
		Date   time.Time
		Close  float64
		Strike float64
	}
	err = tx.Raw(`SELECT ticker, date, close, strike FROM option_quotes WHERE expiry = ? AND ticker IN ? AND date >= ? AND close IS NOT NULL
		ORDER BY date, ticker`, expiry, tickers, from).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("option closes: %w", err)
	}
	closes := make([]strategy.LegClose, len(rows))
	for i, r := range rows {
		closes[i] = strategy.LegClose{Ticker: r.Ticker, Date: r.Date, Close: r.Close, Strike: r.Strike}
	}
	return closes, nil
}

// Option implements market.Reader.
func (MarketRepository) Option(ctx context.Context, ticker string, expiry time.Time) (market.OptionQuote, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return market.OptionQuote{}, err
	}
	var row optionRow
	found := tx.Raw("SELECT * FROM option_quotes WHERE ticker = ? AND expiry = ? AND date = last_date", ticker, expiry).Scan(&row)
	if found.Error == nil && found.RowsAffected == 0 {
		return market.OptionQuote{}, market.ErrOptionNotFound
	}
	return row.toDomain(), found.Error
}

// LastCloses implements journal marks: the last close of each share and of
// each option of an expiry, leaving out those that never traded.
func (MarketRepository) LastCloses(ctx context.Context, contracts []journal.Contract) (map[journal.Contract]journal.Mark, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	type closeRow struct {
		Ticker string
		Date   time.Time
		Close  float64
	}
	byExpiry := map[time.Time][]journal.Contract{}
	var shares []string
	for _, c := range contracts {
		if c.Expiry.IsZero() {
			shares = append(shares, c.Ticker)
		} else {
			byExpiry[c.Expiry] = append(byExpiry[c.Expiry], c)
		}
	}
	marks := map[journal.Contract]journal.Mark{}
	put := func(rows []closeRow, contract func(ticker string) []journal.Contract) {
		for _, r := range rows {
			price, ok := journal.PriceOf(r.Close)
			if !ok {
				continue
			}
			for _, c := range contract(r.Ticker) {
				marks[c] = journal.Mark{Price: price, Day: r.Date}
			}
		}
	}
	if len(shares) > 0 {
		var rows []closeRow
		if err := tx.Raw(`SELECT DISTINCT ON (ticker) ticker, date, close FROM daily_bars WHERE ticker IN ? ORDER BY ticker, date DESC`,
			shares).Scan(&rows).Error; err != nil {
			return nil, fmt.Errorf("last closes of shares: %w", err)
		}
		put(rows, func(ticker string) []journal.Contract { return []journal.Contract{{Ticker: ticker}} })
	}
	for expiry, group := range byExpiry {
		tickers := make([]string, len(group))
		for i, c := range group {
			tickers[i] = c.Ticker
		}
		var rows []closeRow
		if err := tx.Raw(`SELECT DISTINCT ON (o.ticker) o.ticker, p.date, p.close / 10000.0::float8 AS close
			FROM options o JOIN option_prices p ON p.option_id = o.id
			WHERE o.expiry = ? AND o.ticker IN ? AND p.close IS NOT NULL ORDER BY o.ticker, p.date DESC`,
			expiry, tickers).Scan(&rows).Error; err != nil {
			return nil, fmt.Errorf("last closes of options: %w", err)
		}
		put(rows, func(ticker string) []journal.Contract {
			var out []journal.Contract
			for _, c := range group {
				if c.Ticker == ticker {
					out = append(out, c)
				}
			}
			return out
		})
	}
	return marks, nil
}

// WatchedOptions implements market.WatchedOptions: the options of the latest
// ideas whose entry a user follows, through a function that tells nothing of
// the users.
func (MarketRepository) WatchedOptions(ctx context.Context, most int) ([]string, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var tickers []string
	if err := tx.Raw("SELECT t FROM watched_option_tickers(?) t", most).Scan(&tickers).Error; err != nil {
		return nil, fmt.Errorf("watched options: %w", err)
	}
	return tickers, nil
}

// MovesOnResults returns how much a share moved on each of the last results
// of its company before a day, newest first: from the close of the session
// before the day the CVM received them to the close of the session after it,
// so that results out before the open and after the close both count.
func (MarketRepository) MovesOnResults(ctx context.Context, ticker string, before time.Time, limit int) ([]float64, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var moves []float64
	err = tx.Raw(`WITH released AS (
			SELECT r.received_on FROM company_releases r JOIN company_tickers t ON t.cnpj = r.cnpj
			WHERE t.ticker = ? AND r.received_on < ? ORDER BY r.received_on DESC LIMIT ?)
		SELECT abs(after.close / prior.close - 1) FROM released
		CROSS JOIN LATERAL (SELECT close FROM daily_bars WHERE ticker = ? AND date < released.received_on ORDER BY date DESC LIMIT 1) prior
		CROSS JOIN LATERAL (SELECT close FROM daily_bars WHERE ticker = ? AND date > released.received_on AND date <= ?
			ORDER BY date LIMIT 1) after
		ORDER BY released.received_on DESC`, ticker, before, limit, ticker, ticker, before).Scan(&moves).Error
	if err != nil {
		return nil, fmt.Errorf("moves on results: %w", err)
	}
	return moves, nil
}
