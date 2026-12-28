package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"time"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// FundamentalsRepository keeps the open data of the CVM.
type FundamentalsRepository struct {
	// Log, when set, gets the time and the rows of each query that reads
	// every company.
	Log *slog.Logger
}

var _ appfundamentals.Store = FundamentalsRepository{}

// The patterns match the checks of the tables, so that one odd row of the
// CVM is left out instead of failing the whole archive.
var (
	cnpjPattern    = regexp.MustCompile(`^[0-9]{2}\.[0-9]{3}\.[0-9]{3}/[0-9]{4}-[0-9]{2}$`)
	cvmCodePattern = regexp.MustCompile(`^[0-9]{1,10}$`)
	tickerPattern  = regexp.MustCompile(`^[A-Z][A-Z0-9]{3}[0-9]{1,2}$`)
)

const maxStamp = 200

// Stamps implements appfundamentals.Store.
func (FundamentalsRepository) Stamps(ctx context.Context) (map[string]string, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct{ Name, Stamp string }
	if err := tx.Raw(`SELECT name, stamp FROM cvm_archives`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("archive stamps: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Name] = r.Stamp
	}
	return out, nil
}

// SetStamp implements appfundamentals.Store.
func (FundamentalsRepository) SetStamp(ctx context.Context, name, stamp string) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	err = tx.Exec(`INSERT INTO cvm_archives (name, stamp) VALUES (?, ?)
		ON CONFLICT (name) DO UPDATE SET stamp = excluded.stamp, imported_at = now()`, name, clip(stamp, maxStamp)).Error
	if err != nil {
		return fmt.Errorf("archive stamp: %w", err)
	}
	return nil
}

// SaveRegister implements appfundamentals.Store. A ticker moves to the
// company that lists it now.
func (FundamentalsRepository) SaveRegister(ctx context.Context, companies []fundamentals.Company) (int, error) {
	type companyRow struct {
		CNPJ     string `json:"cnpj"`
		CVMCode  string `json:"cvm_code"`
		Name     string `json:"name"`
		Sector   string `json:"sector"`
		Activity string `json:"activity"`
	}
	type tickerRow struct {
		Ticker string `json:"ticker"`
		CNPJ   string `json:"cnpj"`
		Class  string `json:"class"`
	}
	var rows []companyRow
	var tickers []tickerRow
	// One INSERT cannot write a row twice: a ticker filed again, by the same
	// company or another, keeps its first listing.
	saved := map[string]bool{}
	for _, c := range companies {
		if !cnpjPattern.MatchString(c.CNPJ) || !cvmCodePattern.MatchString(c.CVMCode) || c.Name == "" {
			continue
		}
		rows = append(rows, companyRow{c.CNPJ, c.CVMCode, clip(c.Name, 300), clip(c.Sector, 200), clip(c.Activity, 2000)})
		for _, l := range c.Listings {
			if !tickerPattern.MatchString(l.Ticker) || l.Class != fundamentals.Ordinary && l.Class != fundamentals.Preferred {
				continue
			}
			if saved[l.Ticker] {
				continue
			}
			saved[l.Ticker] = true
			tickers = append(tickers, tickerRow{l.Ticker, c.CNPJ, string(l.Class)})
		}
	}
	if len(rows) == 0 {
		return 0, nil
	}
	err := execJSON(ctx, `INSERT INTO companies (cnpj, cvm_code, name, sector, activity)
		SELECT * FROM json_to_recordset(?::json) AS r(cnpj text, cvm_code text, name text, sector text, activity text)
		ON CONFLICT (cnpj) DO UPDATE SET cvm_code = excluded.cvm_code, name = excluded.name, sector = excluded.sector,
			activity = excluded.activity, updated_at = now()`, rows)
	if err != nil {
		return 0, fmt.Errorf("save companies: %w", err)
	}
	err = execJSON(ctx, `DELETE FROM company_tickers WHERE cnpj IN (SELECT cnpj FROM json_to_recordset(?::json) AS r(cnpj text))`, rows)
	if err != nil {
		return 0, fmt.Errorf("clear tickers: %w", err)
	}
	if len(tickers) > 0 {
		err = execJSON(ctx, `INSERT INTO company_tickers (ticker, cnpj, class)
			SELECT * FROM json_to_recordset(?::json) AS r(ticker text, cnpj text, class text)
			ON CONFLICT (ticker) DO UPDATE SET cnpj = excluded.cnpj, class = excluded.class`, tickers)
		if err != nil {
			return 0, fmt.Errorf("save tickers: %w", err)
		}
	}
	return len(rows), nil
}

// latest keeps, of the values with the same key, the one of the newest filing.
func latest[T any, K comparable](values []fundamentals.Filed[T], key func(T) K) []fundamentals.Filed[T] {
	best := map[K]int{}
	var out []fundamentals.Filed[T]
	for _, v := range values {
		k := key(v.Value)
		if i, ok := best[k]; ok {
			if v.Newer(out[i].Filing) {
				out[i] = v
			}
			continue
		}
		best[k] = len(out)
		out = append(out, v)
	}
	return out
}

type flowKey struct {
	cnpj       string
	basis      fundamentals.Basis
	start, end time.Time
}

type endKey struct {
	cnpj  string
	basis fundamentals.Basis
	end   time.Time
}

// SaveStatements implements appfundamentals.Store. A row replaces a stored
// one only when its filing is as new or newer.
func (FundamentalsRepository) SaveStatements(ctx context.Context, s fundamentals.Statements) (int, error) {
	type flowRow struct {
		CNPJ             string  `json:"cnpj"`
		Basis            string  `json:"basis"`
		Start            isoDate `json:"start_date"`
		End              isoDate `json:"end_date"`
		FiledFor         isoDate `json:"filed_for"`
		Version          int     `json:"version"`
		Revenue          int64   `json:"revenue"`
		EBIT             int64   `json:"ebit"`
		NetIncome        int64   `json:"net_income"`
		ControllerIncome int64   `json:"controller_income"`
		DandA            int64   `json:"d_and_a"`
		InterestOnEquity int64   `json:"interest_on_equity"`
		Dividends        int64   `json:"dividends"`
		EPS              float64 `json:"eps"`
		ValueAdded       bool    `json:"value_added"`
	}
	type balanceRow struct {
		CNPJ        string  `json:"cnpj"`
		Basis       string  `json:"basis"`
		End         isoDate `json:"end_date"`
		FiledFor    isoDate `json:"filed_for"`
		Version     int     `json:"version"`
		Cash        int64   `json:"cash"`
		Investments int64   `json:"investments"`
		ShortDebt   int64   `json:"short_debt"`
		LongDebt    int64   `json:"long_debt"`
		Equity      int64   `json:"equity"`
		Minority    int64   `json:"minority"`
	}
	type capitalRow struct {
		CNPJ              string  `json:"cnpj"`
		End               isoDate `json:"end_date"`
		FiledFor          isoDate `json:"filed_for"`
		Version           int     `json:"version"`
		Ordinary          int64   `json:"ordinary"`
		Preferred         int64   `json:"preferred"`
		TreasuryOrdinary  int64   `json:"treasury_ordinary"`
		TreasuryPreferred int64   `json:"treasury_preferred"`
	}
	var flows []flowRow
	for _, f := range latest(s.Flows, func(f fundamentals.Flow) flowKey { return flowKey{f.CNPJ, f.Basis, f.Start, f.End} }) {
		v := f.Value
		if cnpjPattern.MatchString(v.CNPJ) && !v.End.Before(v.Start) && validBasis(v.Basis) {
			flows = append(flows, flowRow{v.CNPJ, string(v.Basis), isoDate(v.Start), isoDate(v.End), isoDate(f.FiledFor), f.Version, int64(v.Revenue),
				int64(v.EBIT), int64(v.NetIncome), int64(v.ControllerIncome), int64(v.DandA), int64(v.InterestOnEquity), int64(v.Dividends), v.EPS, v.ValueAdded})
		}
	}
	var balances []balanceRow
	for _, b := range latest(s.Balances, func(b fundamentals.Balance) endKey { return endKey{b.CNPJ, b.Basis, b.End} }) {
		v := b.Value
		if cnpjPattern.MatchString(v.CNPJ) && validBasis(v.Basis) {
			balances = append(balances, balanceRow{v.CNPJ, string(v.Basis), isoDate(v.End), isoDate(b.FiledFor), b.Version, int64(v.Cash), int64(v.Investments),
				int64(v.ShortDebt), int64(v.LongDebt), int64(v.Equity), int64(v.Minority)})
		}
	}
	var capital []capitalRow
	for _, c := range latest(s.Capital, func(c fundamentals.Capital) endKey { return endKey{c.CNPJ, "", c.End} }) {
		v := c.Value
		if cnpjPattern.MatchString(v.CNPJ) && min(v.Ordinary, v.Preferred, v.TreasuryOrdinary, v.TreasuryPreferred) >= 0 {
			capital = append(capital, capitalRow{v.CNPJ, isoDate(v.End), isoDate(c.FiledFor), c.Version, v.Ordinary, v.Preferred,
				v.TreasuryOrdinary, v.TreasuryPreferred})
		}
	}
	type releaseRow struct {
		CNPJ     string  `json:"cnpj"`
		End      isoDate `json:"period_end"`
		Received isoDate `json:"received_on"`
	}
	var releases []releaseRow
	seen := map[releaseRow]bool{}
	for _, r := range s.Releases {
		row := releaseRow{r.CNPJ, isoDate(r.PeriodEnd), isoDate(r.Received)}
		if cnpjPattern.MatchString(r.CNPJ) && !r.Received.Before(r.PeriodEnd) && !seen[row] {
			seen[row] = true
			releases = append(releases, row)
		}
	}
	const newer = ` WHERE (excluded.filed_for, excluded.version) >= (t.filed_for, t.version)`
	steps := []struct {
		rows  any
		count int
		query string
	}{
		{flows, len(flows), `INSERT INTO company_flows AS t (cnpj, basis, start_date, end_date, filed_for, version, revenue, ebit, net_income,
			controller_income, d_and_a, interest_on_equity, dividends, eps, value_added)
			SELECT * FROM json_to_recordset(?::json) AS r(cnpj text, basis text, start_date date,
			end_date date, filed_for date, version int, revenue bigint, ebit bigint, net_income bigint, controller_income bigint,
			d_and_a bigint, interest_on_equity bigint, dividends bigint, eps float8, value_added boolean)
			ON CONFLICT (cnpj, basis, start_date, end_date) DO UPDATE SET filed_for = excluded.filed_for, version = excluded.version,
			revenue = excluded.revenue, ebit = excluded.ebit, net_income = excluded.net_income, controller_income = excluded.controller_income,
			d_and_a = excluded.d_and_a, interest_on_equity = excluded.interest_on_equity, dividends = excluded.dividends, eps = excluded.eps,
			value_added = excluded.value_added` + newer},
		{balances, len(balances), `INSERT INTO company_balances AS t (cnpj, basis, end_date, filed_for, version, cash, investments, short_debt,
			long_debt, equity, minority)
			SELECT * FROM json_to_recordset(?::json) AS r(cnpj text, basis text, end_date date, filed_for date, version int, cash bigint, investments bigint, short_debt bigint, long_debt bigint,
			equity bigint, minority bigint)
			ON CONFLICT (cnpj, basis, end_date) DO UPDATE SET filed_for = excluded.filed_for, version = excluded.version, cash = excluded.cash,
			investments = excluded.investments, short_debt = excluded.short_debt, long_debt = excluded.long_debt,
			equity = excluded.equity, minority = excluded.minority` + newer},
		{capital, len(capital), `INSERT INTO company_capital AS t (cnpj, end_date, filed_for, version, ordinary, preferred, treasury_ordinary,
			treasury_preferred)
			SELECT * FROM json_to_recordset(?::json) AS r(cnpj text,
			end_date date, filed_for date, version int, ordinary bigint, preferred bigint, treasury_ordinary bigint, treasury_preferred bigint)
			ON CONFLICT (cnpj, end_date) DO UPDATE SET filed_for = excluded.filed_for, version = excluded.version,
			ordinary = excluded.ordinary, preferred = excluded.preferred, treasury_ordinary = excluded.treasury_ordinary,
			treasury_preferred = excluded.treasury_preferred` + newer},
		// The first day a period was received is the day it was made public.
		{releases, len(releases), `INSERT INTO company_releases AS t (cnpj, period_end, received_on)
			SELECT cnpj, period_end, min(received_on) FROM json_to_recordset(?::json) AS r(cnpj text, period_end date, received_on date)
			GROUP BY cnpj, period_end
			ON CONFLICT (cnpj, period_end) DO UPDATE SET received_on = least(t.received_on, excluded.received_on)`},
	}
	total := 0
	for _, step := range steps {
		if step.count == 0 {
			continue
		}
		if err := execJSON(ctx, step.query, step.rows); err != nil {
			return total, fmt.Errorf("save statements: %w", err)
		}
		total += step.count
	}
	return total, nil
}

func validBasis(b fundamentals.Basis) bool {
	return b == fundamentals.Consolidated || b == fundamentals.Individual
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

var _ appfundamentals.Reader = FundamentalsRepository{}

type companyRow struct {
	CNPJ     string
	CVMCode  string
	Name     string
	Sector   string
	Activity string
}

type flowRecord struct {
	CNPJ             string
	Basis            string
	StartDate        time.Time
	EndDate          time.Time
	Revenue          int64
	EBIT             int64 `gorm:"column:ebit"`
	NetIncome        int64
	ControllerIncome int64
	DAndA            int64 `gorm:"column:d_and_a"`
	InterestOnEquity int64
	Dividends        int64
	EPS              float64 `gorm:"column:eps"`
	ValueAdded       bool
}

type balanceRecord struct {
	CNPJ        string
	Basis       string
	EndDate     time.Time
	Cash        int64
	Investments int64
	ShortDebt   int64
	LongDebt    int64
	Equity      int64
	Minority    int64
}

type capitalRecord struct {
	CNPJ              string
	EndDate           time.Time
	Ordinary          int64
	Preferred         int64
	TreasuryOrdinary  int64
	TreasuryPreferred int64
}

// Companies implements appfundamentals.Reader.
func (r FundamentalsRepository) Companies(ctx context.Context) ([]appfundamentals.CompanyData, error) {
	return companiesWhere(ctx, r.Log, "", nil)
}

// Company implements appfundamentals.Reader.
func (FundamentalsRepository) Company(ctx context.Context, ticker string) (appfundamentals.CompanyData, error) {
	found, err := companiesWhere(ctx, nil, `WHERE cnpj = (SELECT cnpj FROM company_tickers WHERE ticker = ?)`, []any{ticker})
	if err != nil {
		return appfundamentals.CompanyData{}, err
	}
	if len(found) == 0 {
		return appfundamentals.CompanyData{}, fundamentals.ErrUnknownCompany
	}
	return found[0], nil
}

// companiesWhere reads the companies that match a condition on the CNPJ,
// with all their periods and their last balance sheet and share count.
// Without a condition, the data of the companies that are not registered is
// left out: the archives of the CVM hold more companies than the register.
func companiesWhere(ctx context.Context, log *slog.Logger, where string, args []any) ([]appfundamentals.CompanyData, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	timed := func(part string, started time.Time, rows int) {
		if log != nil {
			fields := []any{"part", "companies." + part, "duration_ms", time.Since(started).Milliseconds()}
			if rows >= 0 {
				fields = append(fields, "rows", rows)
			}
			log.InfoContext(ctx, "screener read", fields...)
		}
	}
	started := time.Now()
	var companies []companyRow
	if err := tx.Raw(`SELECT cnpj, cvm_code, name, sector, activity FROM companies `+where+` ORDER BY cnpj`, args...).
		Scan(&companies).Error; err != nil {
		return nil, fmt.Errorf("read companies: %w", err)
	}
	timed("companies", started, len(companies))
	of := where
	if of == "" {
		of = `WHERE cnpj IN (SELECT cnpj FROM companies)`
	}
	var tickers []struct{ Ticker, CNPJ, Class string }
	var flows []flowRecord
	var balances []balanceRecord
	var capital []capitalRecord
	var releases []struct {
		CNPJ       string
		PeriodEnd  time.Time
		ReceivedOn time.Time
	}
	queries := []struct {
		part  string
		query string
		into  any
		rows  func() int
	}{
		{"tickers", `SELECT ticker, cnpj, class FROM company_tickers ` + of + ` ORDER BY ticker`, &tickers, func() int { return len(tickers) }},
		{"flows", `SELECT cnpj, basis, start_date, end_date, revenue, ebit, net_income, controller_income, d_and_a, interest_on_equity, dividends, eps, value_added
			FROM company_flows ` + of + ` ORDER BY cnpj, end_date, start_date`, &flows, func() int { return len(flows) }},
		{"balances", `SELECT cnpj, basis, end_date, cash, investments, short_debt, long_debt, equity, minority
			FROM company_balances ` + of + ` ORDER BY cnpj, end_date`, &balances, func() int { return len(balances) }},
		{"capital", `SELECT cnpj, end_date, ordinary, preferred, treasury_ordinary, treasury_preferred
			FROM company_capital ` + of + ` ORDER BY cnpj, end_date`, &capital, func() int { return len(capital) }},
		{"releases", `SELECT cnpj, period_end, received_on FROM company_releases ` + of + ` ORDER BY cnpj, period_end`, &releases,
			func() int { return len(releases) }},
	}
	for _, q := range queries {
		started := time.Now()
		if err := tx.Raw(q.query, args...).Scan(q.into).Error; err != nil {
			return nil, fmt.Errorf("read company data: %w", err)
		}
		timed(q.part, started, q.rows())
	}
	started = time.Now()
	byCNPJ := map[string]*appfundamentals.CompanyData{}
	out := make([]appfundamentals.CompanyData, len(companies))
	for i, c := range companies {
		out[i].Company = fundamentals.Company{CNPJ: c.CNPJ, CVMCode: c.CVMCode, Name: c.Name, Sector: c.Sector, Activity: c.Activity}
		byCNPJ[c.CNPJ] = &out[i]
	}
	for _, t := range tickers {
		if c := byCNPJ[t.CNPJ]; c != nil {
			c.Company.Listings = append(c.Company.Listings, fundamentals.Listing{Ticker: t.Ticker, Class: fundamentals.Class(t.Class)})
		}
	}
	for _, f := range flows {
		if c := byCNPJ[f.CNPJ]; c != nil {
			c.Flows = append(c.Flows, fundamentals.Flow{CNPJ: f.CNPJ, Basis: fundamentals.Basis(f.Basis), Start: f.StartDate, End: f.EndDate, Revenue: fundamentals.Money(f.Revenue),
				EBIT: fundamentals.Money(f.EBIT), NetIncome: fundamentals.Money(f.NetIncome), ControllerIncome: fundamentals.Money(f.ControllerIncome),
				DandA: fundamentals.Money(f.DAndA), InterestOnEquity: fundamentals.Money(f.InterestOnEquity), Dividends: fundamentals.Money(f.Dividends), EPS: f.EPS,
				ValueAdded: f.ValueAdded})
		}
	}
	all := map[string][]fundamentals.Balance{}
	for _, b := range balances {
		all[b.CNPJ] = append(all[b.CNPJ], fundamentals.Balance{CNPJ: b.CNPJ, Basis: fundamentals.Basis(b.Basis), End: b.EndDate,
			Cash: fundamentals.Money(b.Cash), Investments: fundamentals.Money(b.Investments), ShortDebt: fundamentals.Money(b.ShortDebt),
			LongDebt: fundamentals.Money(b.LongDebt), Equity: fundamentals.Money(b.Equity), Minority: fundamentals.Money(b.Minority)})
	}
	// One basis per company: consolidated when a year of it was filed.
	for i := range out {
		c := &out[i]
		var kept []fundamentals.Balance
		c.Flows, kept, c.Basis = fundamentals.OneBasis(c.Flows, all[c.Company.CNPJ])
		if len(kept) > 0 {
			c.Balance = &kept[len(kept)-1]
		}
	}
	for _, r := range releases {
		if c := byCNPJ[r.CNPJ]; c != nil {
			c.Releases = append(c.Releases, fundamentals.Release{CNPJ: r.CNPJ, PeriodEnd: r.PeriodEnd, Received: r.ReceivedOn})
		}
	}
	for _, k := range capital {
		if c := byCNPJ[k.CNPJ]; c != nil {
			c.Capitals = append(c.Capitals, fundamentals.Capital{CNPJ: k.CNPJ, End: k.EndDate, Ordinary: k.Ordinary, Preferred: k.Preferred,
				TreasuryOrdinary: k.TreasuryOrdinary, TreasuryPreferred: k.TreasuryPreferred})
		}
	}
	timed("assembly", started, -1)
	started = time.Now()
	var gaps []struct {
		CNPJ, Ticker  string
		Date          time.Time
		Before, After float64
	}
	// The sessions with a new distribution and a far open since the last
	// count of the company: the ten days before give the close to compare.
	// The last count is found once per ticker, and the bars of each ticker
	// since it are read through the key (ticker, date), not by a scan of
	// every bar.
	err = tx.Raw(`WITH t AS MATERIALIZED (
			SELECT ct.ticker, ct.cnpj, max(k.end_date) AS since
			FROM (SELECT ticker, cnpj FROM company_tickers `+of+`) ct JOIN company_capital k ON k.cnpj = ct.cnpj
			GROUP BY ct.ticker, ct.cnpj)
		SELECT cnpj, ticker, date, before, after FROM (
			SELECT t.cnpj, b.ticker, b.date, b.open AS after, b.distribution, t.since,
				lag(b.close) OVER w AS before, lag(b.distribution) OVER w AS prior
			FROM t CROSS JOIN LATERAL (
				SELECT d.ticker, d.date, d.open, d.close, d.distribution FROM daily_bars d
				WHERE d.ticker = t.ticker AND d.date >= t.since - 10 OFFSET 0) b
			WINDOW w AS (PARTITION BY b.ticker ORDER BY b.date)) x
		WHERE date > since AND distribution <> prior AND abs(after / before - 1) > ?
		ORDER BY ticker, date`, append(slices.Clone(args), chart.CorporateActionGap)...).Scan(&gaps).Error
	if err != nil {
		return nil, fmt.Errorf("read price gaps: %w", err)
	}
	timed("gaps", started, len(gaps))
	for _, g := range gaps {
		if c := byCNPJ[g.CNPJ]; c != nil {
			if c.Gaps == nil {
				c.Gaps = map[string][]fundamentals.PriceGap{}
			}
			c.Gaps[g.Ticker] = append(c.Gaps[g.Ticker], fundamentals.PriceGap{Date: g.Date, Before: g.Before, After: g.After})
		}
	}
	return out, nil
}

// Version implements appfundamentals.Reader: the last session, the last
// import of a B3 file and the last import of the CVM.
func (FundamentalsRepository) Version(ctx context.Context) (string, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return "", err
	}
	var version string
	err = tx.Raw(`SELECT concat_ws('|', (SELECT max(date) FROM daily_bars), (SELECT max(imported_at) FROM b3_file_sessions),
		(SELECT max(imported_at) FROM cvm_archives))`).Scan(&version).Error
	if err != nil {
		return "", fmt.Errorf("version of the data: %w", err)
	}
	return version, nil
}

// Closes returns the last closes of each ticker, oldest first.
func (FundamentalsRepository) Closes(ctx context.Context, tickers []string, sessions int) (map[string][]float64, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string][]float64{}
	if len(tickers) == 0 {
		return out, nil
	}
	var rows []struct {
		Ticker string
		Close  float64
	}
	// The sessions fall within twice their length in calendar days; the
	// bound keeps the window off the whole history.
	err = tx.Raw(`SELECT ticker, close FROM (
			SELECT ticker, date, close, row_number() OVER (PARTITION BY ticker ORDER BY date DESC) AS n
			FROM daily_bars
			WHERE ticker IN ? AND date >= (SELECT max(date) FROM daily_bars) - make_interval(days => ? * 2)
		) recent WHERE n <= ? ORDER BY ticker, date`, tickers, sessions, sessions).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read closes: %w", err)
	}
	for _, r := range rows {
		out[r.Ticker] = append(out[r.Ticker], r.Close)
	}
	return out, nil
}

func (FundamentalsRepository) Quotes(ctx context.Context, sessions int) (map[string]appfundamentals.Quote, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Ticker    string
		Date      time.Time
		Close     float64
		Liquidity float64
	}
	err = tx.Raw(`SELECT t.ticker, last.date, last.close,
			(SELECT avg(volume) FROM (SELECT volume FROM daily_bars b WHERE b.ticker = t.ticker ORDER BY date DESC LIMIT ?) v) AS liquidity
		FROM company_tickers t
		CROSS JOIN LATERAL (SELECT date, close FROM daily_bars b WHERE b.ticker = t.ticker ORDER BY date DESC LIMIT 1) last`, sessions).
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read quotes: %w", err)
	}
	out := make(map[string]appfundamentals.Quote, len(rows))
	for _, r := range rows {
		out[r.Ticker] = appfundamentals.Quote{Close: r.Close, Day: r.Date, Liquidity: r.Liquidity}
	}
	return out, nil
}
