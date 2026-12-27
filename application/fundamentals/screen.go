package fundamentals

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
)

// CompanyData is what is stored of a company: its periods, its last
// balance sheet, its share counts and the price gaps of its tickers since
// the last count.
type CompanyData struct {
	Company  fundamentals.Company
	Flows    []fundamentals.Flow
	Balance  *fundamentals.Balance
	Capitals []fundamentals.Capital
	// Releases tell when each period was made public, oldest first.
	Releases []fundamentals.Release
	Gaps     map[string][]fundamentals.PriceGap
	// Basis of the flows and the balance sheet.
	Basis fundamentals.Basis
}

// Quote is the last close of a ticker and its average traded value.
type Quote struct {
	Close     float64
	Day       time.Time
	Liquidity float64
}

// Reader reads the stored data of the screener.
type Reader interface {
	// Version changes whenever the data below may have: a new session or a
	// new import of the CVM.
	Version(ctx context.Context) (string, error)
	Companies(ctx context.Context) ([]CompanyData, error)
	// Company returns the company that lists a ticker, or
	// fundamentals.ErrUnknownCompany.
	Company(ctx context.Context, ticker string) (CompanyData, error)
	// Quotes averages the traded value over the last sessions of each ticker.
	Quotes(ctx context.Context, sessions int) (map[string]Quote, error)
	// Closes returns the last closes of each ticker, oldest first.
	Closes(ctx context.Context, tickers []string, sessions int) (map[string][]float64, error)
}

// Settings reads the platform settings.
type Settings interface {
	All(ctx context.Context) (map[string]string, error)
}

// Overrides replace thresholds of the settings for one screen.
type Overrides struct {
	MinDividendYield *float64
	MinPriceEarnings *float64
	MaxPriceEarnings *float64
	MinROE           *float64
	MinNetMargin     *float64
	MaxNetDebt       *float64
	MinGrowth        *float64
}

func (o Overrides) apply(th *fundamentals.Thresholds) {
	for _, p := range []struct {
		value  *float64
		target *float64
	}{
		{o.MinDividendYield, &th.MinDividendYield}, {o.MinPriceEarnings, &th.MinPriceEarnings}, {o.MaxPriceEarnings, &th.MaxPriceEarnings},
		{o.MinROE, &th.MinROE}, {o.MinNetMargin, &th.MinNetMargin}, {o.MaxNetDebt, &th.MaxNetDebt}, {o.MinGrowth, &th.MinGrowth},
	} {
		if p.value != nil {
			*p.target = *p.value
		}
	}
}

// Sort orders the screened shares.
type Sort string

// The orders besides one criterion each, named after it.
const (
	// ByRank is the MGD rank, the lowest sum first.
	ByRank Sort = "rank"
	// ByScore puts the most criteria passed first.
	ByScore Sort = "score"
	// ByLiquidity puts the most traded first.
	ByLiquidity Sort = "liquidity"
	// ByChange puts the best last session first, ByMarketCap the most
	// valuable, ByPriceToBook the lowest P/VP.
	ByChange      Sort = "change"
	ByMarketCap   Sort = "market_cap"
	ByPriceToBook Sort = "price_to_book"
)

// Valid tells a known order.
func (s Sort) Valid() bool {
	return slices.Contains([]Sort{ByRank, ByScore, ByLiquidity, ByChange, ByMarketCap, ByPriceToBook}, s) ||
		slices.Contains(fundamentals.Criteria(), fundamentals.Criterion(s))
}

// trendSessions are the closes of a row: about three months.
const trendSessions = 63

// higherFirst tells the criteria whose higher values sort first.
var higherFirst = map[fundamentals.Criterion]bool{fundamentals.DividendYield: true, fundamentals.ReturnOnEquity: true,
	fundamentals.NetMargin: true, fundamentals.ProfitGrowth: true}

// ScreenInput chooses the shares.
type ScreenInput struct {
	User   identity.Identity
	Sector string
	// MinLiquidity replaces the least traded value of the settings.
	MinLiquidity *float64
	Overrides    Overrides
	// Require leaves out the shares that fail any of these criteria or whose
	// data does not decide them. Ignore leaves these out of the score and the
	// rank. MinTier, when set, keeps the shares of that tier or better.
	Require []fundamentals.Criterion
	Ignore  []fundamentals.Criterion
	MinTier fundamentals.Tier
	// Sort is the order, the MGD rank when empty.
	Sort Sort
}

// Row is a ticker with the evaluation of its company.
type Row struct {
	Ticker     string
	Class      fundamentals.Class
	Company    fundamentals.Company
	Quote      Quote
	Evaluation fundamentals.Evaluation
	// Rank is the sum of the positions of the MGD rank, and Position the
	// place of the row: the lowest sum first.
	Rank     int
	Position int
	// Closes are the last closes, oldest first, and Change the change of
	// the last session; nil without two closes.
	Closes []float64
	Change *float64
	// Releases tell when the company made each period public.
	Releases []fundamentals.Release
}

// Screened is the result of a screen.
type Screened struct {
	Rows         []Row
	Sectors      []string
	Thresholds   fundamentals.Thresholds
	MinLiquidity float64
	// Defaults and DefaultLiquidity are the settings, before the overrides.
	Defaults         fundamentals.Thresholds
	DefaultLiquidity float64
	Sessions         int
	// UnknownLeftOut counts the shares left out because the data did not
	// decide a required criterion.
	UnknownLeftOut int
}

// staleAfter leaves out tickers that stopped trading.
const staleAfter = 10 * 24 * time.Hour

// Screen evaluates the liquid shares and ranks them.
type Screen struct {
	tx       application.Transactor
	reader   Reader
	settings Settings

	// The market changes once a session, so it is read once per version of
	// the data and shared by every screen. It holds only public data. When
	// the version changes, the screens keep the market already read while
	// the new one is read in the background: an import changes the version
	// at every archive it saves.
	mu         sync.Mutex
	market     *listed
	refreshing bool
	// reading lets one read of the market run at a time.
	reading sync.Mutex
}

// refreshTimeout bounds a read of the market in the background.
const refreshTimeout = 5 * time.Minute

// listed is what every screen reads: the companies, their quotes and the
// closes of the shares that trade.
type listed struct {
	version   string
	sessions  int
	companies []CompanyData
	quotes    map[string]Quote
	closes    map[string][]float64
}

// NewScreen wires the use case.
func NewScreen(tx application.Transactor, reader Reader, settings Settings) *Screen {
	return &Screen{tx: tx, reader: reader, settings: settings}
}

// Warm reads the market ahead of the first screen.
func (uc *Screen) Warm(ctx context.Context) error {
	var values map[string]string
	err := uc.tx.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		values, err = uc.settings.All(ctx)
		return err
	})
	if err != nil {
		return err
	}
	_, _, sessions := settings.Values(values).Screen()
	_, err = uc.read(ctx, sessions, true)
	return err
}

// marketOf returns the market of the sessions of liquidity. Without one it
// reads it; with one of an older version of the data it returns it and reads
// the new one in the background, once.
func (uc *Screen) marketOf(ctx context.Context, tenant uuid.UUID, sessions int) (*listed, error) {
	var version string
	err := uc.tx.WithTenant(ctx, tenant, func(ctx context.Context) (err error) {
		version, err = uc.reader.Version(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the market: %w", err)
	}
	uc.mu.Lock()
	m := uc.market
	if m != nil && m.sessions == sessions {
		if m.version != version && !uc.refreshing {
			uc.refreshing = true
			go uc.refresh(context.WithoutCancel(ctx), sessions)
		}
		uc.mu.Unlock()
		return m, nil
	}
	uc.mu.Unlock()
	return uc.read(ctx, sessions, false)
}

// refresh reads the market in the background. A failed read keeps the
// market already read, and the next screen tries again.
func (uc *Screen) refresh(ctx context.Context, sessions int) {
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	_, _ = uc.read(ctx, sessions, true)
	uc.mu.Lock()
	uc.refreshing = false
	uc.mu.Unlock()
}

// read reads the market of the current version of the data and keeps it.
// Unless asked again, a market of the sessions read while waiting is
// returned. The data has no tenant; the system tenant only opens the
// transaction.
func (uc *Screen) read(ctx context.Context, sessions int, again bool) (*listed, error) {
	uc.reading.Lock()
	defer uc.reading.Unlock()
	if !again {
		uc.mu.Lock()
		m := uc.market
		uc.mu.Unlock()
		if m != nil && m.sessions == sessions {
			return m, nil
		}
	}
	fresh := &listed{sessions: sessions}
	err := uc.tx.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		if fresh.version, err = uc.reader.Version(ctx); err != nil {
			return err
		}
		if fresh.companies, err = uc.reader.Companies(ctx); err != nil {
			return err
		}
		if fresh.quotes, err = uc.reader.Quotes(ctx, sessions); err != nil {
			return err
		}
		var tickers []string
		for t := range freshQuotes(fresh.quotes) {
			tickers = append(tickers, t)
		}
		slices.Sort(tickers)
		fresh.closes, err = uc.reader.Closes(ctx, tickers, trendSessions)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the market: %w", err)
	}
	uc.mu.Lock()
	uc.market = fresh
	uc.mu.Unlock()
	return fresh, nil
}

// Execute returns the shares that trade at least the least traded value, in
// the order of the MGD rank.
func (uc *Screen) Execute(ctx context.Context, input ScreenInput) (Screened, error) {
	var values map[string]string
	err := uc.tx.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		values, err = uc.settings.All(ctx)
		return err
	})
	if err != nil {
		return Screened{}, err
	}
	th, minLiquidity, sessions := settings.Values(values).Screen()
	out := Screened{Defaults: th, DefaultLiquidity: minLiquidity, Sessions: sessions}
	input.Overrides.apply(&th)
	if input.MinLiquidity != nil {
		minLiquidity = *input.MinLiquidity
	}
	out.Thresholds, out.MinLiquidity = th, minLiquidity
	m, err := uc.marketOf(ctx, input.User.TenantID, sessions)
	if err != nil {
		return Screened{}, err
	}
	companies, fresh := m.companies, freshQuotes(m.quotes)
	sectors := map[string]bool{}
	for _, c := range companies {
		if c.Balance == nil || len(c.Capitals) == 0 || len(c.Flows) == 0 {
			continue
		}
		var liquid []fundamentals.Listing
		for _, l := range c.Company.Listings {
			if q, ok := fresh[l.Ticker]; ok && q.Liquidity >= minLiquidity {
				liquid = append(liquid, l)
			}
		}
		if len(liquid) == 0 {
			continue
		}
		sectors[c.Company.Sector] = true
		if input.Sector != "" && c.Company.Sector != input.Sector {
			continue
		}
		evaluation := Evaluate(c, fresh, th).Without(input.Ignore...)
		if meets, unknown := evaluation.Meets(input.Require); !meets {
			if unknown {
				out.UnknownLeftOut += len(liquid)
			}
			continue
		}
		if input.MinTier != "" && !evaluation.Tier().AtLeast(input.MinTier) {
			continue
		}
		company := c.Company
		company.Listings = nil
		for _, l := range liquid {
			out.Rows = append(out.Rows, Row{Ticker: l.Ticker, Class: l.Class, Company: company, Quote: fresh[l.Ticker], Evaluation: evaluation,
				Releases: c.Releases})
		}
	}
	trends(m.closes, out.Rows)
	evaluations := make([]fundamentals.Evaluation, len(out.Rows))
	for i, r := range out.Rows {
		evaluations[i] = r.Evaluation
	}
	for i, sum := range fundamentals.Rank(evaluations, input.Ignore...) {
		out.Rows[i].Rank = sum
	}
	slices.SortFunc(out.Rows, func(a, b Row) int {
		byRank := cmp.Or(cmp.Compare(a.Rank, b.Rank), cmp.Compare(b.Evaluation.Score, a.Evaluation.Score))
		return cmp.Or(compareBy(input.Sort, a, b), byRank, cmp.Compare(a.Ticker, b.Ticker))
	})
	for i := range out.Rows {
		out.Rows[i].Position = i + 1
	}
	for s := range sectors {
		out.Sectors = append(out.Sectors, s)
	}
	slices.Sort(out.Sectors)
	return out, nil
}

// trends gives each row its last closes and the change of its last session.
func trends(closes map[string][]float64, rows []Row) {
	for i := range rows {
		c := closes[rows[i].Ticker]
		rows[i].Closes = c
		if n := len(c); n >= 2 && c[n-2] > 0 {
			rows[i].Change = new(c[n-1]/c[n-2] - 1)
		}
	}
}

// compareBy orders two rows by the chosen sort, the unknown values last. The
// rank, the default, is left to the caller.
func compareBy(s Sort, a, b Row) int {
	switch s {
	case "", ByRank:
		return 0
	case ByScore:
		return cmp.Compare(b.Evaluation.Score, a.Evaluation.Score)
	case ByLiquidity:
		return cmp.Compare(b.Quote.Liquidity, a.Quote.Liquidity)
	case ByChange:
		return unknownLast(a.Change, b.Change, true)
	case ByMarketCap:
		return unknownLast(a.Evaluation.MarketCap, b.Evaluation.MarketCap, true)
	case ByPriceToBook:
		return unknownLast(a.Evaluation.PriceToBook, b.Evaluation.PriceToBook, false)
	}
	c := fundamentals.Criterion(s)
	return unknownLast(a.Evaluation.Metrics[c].Value, b.Evaluation.Metrics[c].Value, higherFirst[c])
}

// unknownLast compares two values, the higher first when asked, the
// unknown ones last.
func unknownLast(x, y *float64, higher bool) int {
	switch {
	case x == nil && y == nil:
		return 0
	case x == nil:
		return 1
	case y == nil:
		return -1
	case higher:
		return cmp.Compare(*y, *x)
	}
	return cmp.Compare(*x, *y)
}

// freshQuotes keeps the tickers that traded near the latest session.
func freshQuotes(quotes map[string]Quote) map[string]Quote {
	var latest time.Time
	for _, q := range quotes {
		if q.Day.After(latest) {
			latest = q.Day
		}
	}
	out := map[string]Quote{}
	for t, q := range quotes {
		if latest.Sub(q.Day) <= staleAfter {
			out[t] = q
		}
	}
	return out
}

// Evaluate applies the criteria to a company, priced at the closes of its
// tickers: the most traded ticker of each class.
func Evaluate(c CompanyData, quotes map[string]Quote, th fundamentals.Thresholds) fundamentals.Evaluation {
	in := fundamentals.Inputs{Company: c.Company, Flows: c.Flows, Shares: map[fundamentals.Class]int64{}, Prices: map[fundamentals.Class]float64{}}
	if c.Balance != nil {
		in.Balance = *c.Balance
	}
	priced := pricedTickers(c.Company, quotes)
	for class, ticker := range priced {
		in.Prices[class] = quotes[ticker].Close
	}
	// A count whose unit could not be checked would price the company a
	// thousand times off: its market value is left unknown.
	if shares := Shares(c, quotes); shares.Verified {
		in.Shares[fundamentals.Ordinary], in.Shares[fundamentals.Preferred] = shares.Ordinary, shares.Preferred
	}
	return fundamentals.Evaluate(in, th)
}

// pricedTickers returns the most traded ticker of each class with a quote.
func pricedTickers(company fundamentals.Company, quotes map[string]Quote) map[fundamentals.Class]string {
	out, traded := map[fundamentals.Class]string{}, map[fundamentals.Class]float64{}
	for _, l := range company.Listings {
		if q, ok := quotes[l.Ticker]; ok && (out[l.Class] == "" || q.Liquidity > traded[l.Class]) {
			out[l.Class], traded[l.Class] = l.Ticker, q.Liquidity
		}
	}
	return out
}

// Shares returns the shares outstanding of a company today: its last count,
// in units, after the splits and groupings since then. A class without a
// quoted ticker follows the gaps of the other.
func Shares(c CompanyData, quotes map[string]Quote) fundamentals.ShareCount {
	priced := pricedTickers(c.Company, quotes)
	on, pn := priced[fundamentals.Ordinary], priced[fundamentals.Preferred]
	if on == "" {
		on = pn
	}
	if pn == "" {
		pn = on
	}
	return fundamentals.SharesFrom(c.Flows, c.Capitals).After(c.Gaps[on], c.Gaps[pn])
}

// Detail is a company with its periods and evaluation.
type Detail struct {
	CompanyData
	Quotes     map[string]Quote
	Shares     fundamentals.ShareCount
	Evaluation fundamentals.Evaluation
	Thresholds fundamentals.Thresholds
	// NextRelease is when the company is estimated to make its next results
	// public, after the last session of its shares; nil when unknown.
	NextRelease *time.Time
}

// Company returns the company that lists a ticker, with the numbers behind
// its evaluation.
func (uc *Screen) Company(ctx context.Context, user identity.Identity, ticker string) (Detail, error) {
	var values map[string]string
	err := uc.tx.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		values, err = uc.settings.All(ctx)
		return err
	})
	if err != nil {
		return Detail{}, err
	}
	th, _, sessions := settings.Values(values).Screen()
	m, err := uc.marketOf(ctx, user.TenantID, sessions)
	if err != nil {
		return Detail{}, err
	}
	var d Detail
	err = uc.tx.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		d.CompanyData, err = uc.reader.Company(ctx, ticker)
		return err
	})
	if err != nil {
		return Detail{}, err
	}
	fresh := freshQuotes(m.quotes)
	d.Quotes = map[string]Quote{}
	for _, l := range d.Company.Listings {
		if q, ok := fresh[l.Ticker]; ok {
			d.Quotes[l.Ticker] = q
		}
	}
	d.Evaluation, d.Thresholds = Evaluate(d.CompanyData, d.Quotes, th), th
	d.Shares = Shares(d.CompanyData, d.Quotes)
	var last time.Time
	for _, q := range d.Quotes {
		if q.Day.After(last) {
			last = q.Day
		}
	}
	if next, ok := fundamentals.NextRelease(d.Releases, last); ok && !last.IsZero() {
		d.NextRelease = &next
	}
	return d, nil
}
