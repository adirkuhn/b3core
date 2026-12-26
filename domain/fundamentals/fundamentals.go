// Package fundamentals screens shares by the statements that companies file
// with the CVM: the six criteria, their score and the MGD rank.
package fundamentals

import (
	"cmp"
	"errors"
	"github.com/adirkuhn/b3core/domain/chart"
	"math"
	"slices"
	"strings"
	"time"
)

// Money is an amount in reais. Statements are filed in thousands, so whole
// reais lose nothing.
type Money int64

// Class is the kind of share that a ticker trades.
type Class string

// The classes.
const (
	Ordinary  Class = "ON"
	Preferred Class = "PN"
)

// Company is a listed company with its tickers.
type Company struct {
	CNPJ     string
	CVMCode  string
	Name     string
	Sector   string
	Activity string
	Listings []Listing
}

// Listing is a ticker of a company.
type Listing struct {
	Ticker string
	Class  Class
}

// Financial reports whether the company is a bank, an insurer or another
// financial institution, whose statements have no margin or EBITDA in the
// usual sense.
func (c Company) Financial() bool {
	s := strings.ToLower(c.Sector)
	for _, word := range []string{"banco", "segur", "intermediação financeira", "arrendamento mercantil", "crédito"} {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}

// Flow is what a company reported for a period, from the income statement
// and the statement of value added, consolidated.
type Flow struct {
	CNPJ  string
	Basis Basis
	Start time.Time
	End   time.Time
	// Revenue is the net revenue, EBIT the result before the financial result
	// and taxes, NetIncome the profit of the period, ControllerIncome its
	// share of the shareholders of the company.
	Revenue          Money
	EBIT             Money
	NetIncome        Money
	ControllerIncome Money
	// DandA is depreciation, amortisation and depletion, as the statement of
	// value added shows them: negative.
	DandA Money
	// InterestOnEquity and Dividends are the remuneration of the shareholders.
	InterestOnEquity Money
	Dividends        Money
	// EPS is the basic profit per ordinary share in reais, or zero.
	EPS float64
	// ValueAdded reports whether the statement of value added was filed for
	// the period. It is filed for the year to date only, so a single quarter
	// has no DandA, InterestOnEquity or Dividends: they are unknown, not zero.
	ValueAdded bool
}

// Basis tells whether statements consolidate the subsidiaries. Companies
// without subsidiaries file individual statements only.
type Basis string

const (
	Consolidated Basis = "consolidated"
	Individual   Basis = "individual"
)

// OneBasis keeps the statements of one basis: consolidated when a full year
// of it was filed, else individual. A mix would add up different perimeters.
func OneBasis(flows []Flow, balances []Balance) ([]Flow, []Balance, Basis) {
	basis := Individual
	for _, f := range flows {
		if f.Basis == Consolidated && f.FullYear() {
			basis = Consolidated
			break
		}
	}
	keptFlows := slices.DeleteFunc(slices.Clone(flows), func(f Flow) bool { return f.Basis != basis })
	keptBalances := slices.DeleteFunc(slices.Clone(balances), func(b Balance) bool { return b.Basis != basis })
	return keptFlows, keptBalances, basis
}

// FullYear reports whether the flow covers twelve months.
func (f Flow) FullYear() bool { return f.End.Equal(f.Start.AddDate(1, 0, -1)) }

// plus adds or subtracts the amounts of another flow.
func (f Flow) plus(o Flow, sign Money) Flow {
	f.Revenue += sign * o.Revenue
	f.EBIT += sign * o.EBIT
	f.NetIncome += sign * o.NetIncome
	f.ControllerIncome += sign * o.ControllerIncome
	f.DandA += sign * o.DandA
	f.InterestOnEquity += sign * o.InterestOnEquity
	f.Dividends += sign * o.Dividends
	f.ValueAdded = f.ValueAdded && o.ValueAdded
	return f
}

// Balance is the consolidated balance sheet at the end of a period.
type Balance struct {
	CNPJ        string
	Basis       Basis
	End         time.Time
	Cash        Money
	Investments Money
	ShortDebt   Money
	LongDebt    Money
	Equity      Money
	// Minority is the equity of the non-controlling shareholders, part of Equity.
	Minority Money
}

// Capital is the number of shares at the end of a period.
type Capital struct {
	CNPJ              string
	End               time.Time
	Ordinary          int64
	Preferred         int64
	TreasuryOrdinary  int64
	TreasuryPreferred int64
}

// ShareCount is the number of shares outstanding of the latest count.
type ShareCount struct {
	End       time.Time
	Ordinary  int64
	Preferred int64
	// Verified reports that the unit of the count was checked against the
	// profit per share. Without it the count is as filed and is not used.
	Verified bool
	// Jump reports a change of more than half or double between two counts,
	// other than a change of unit: a split, a grouping or an offer.
	Jump bool
	// Split reports that a split or grouping since the count was applied.
	Split bool
}

// PriceGap is a session where the exchange marked a new distribution and
// the price opened far from the last close: a split, a grouping or a bonus
// in shares. Prices are not adjusted, so the gap tells the ratio.
type PriceGap struct {
	Date   time.Time
	Before float64 // the close of the session before
	After  float64 // the open of the session
}

// SplitRatio returns the new shares for each old one that a gap tells, and
// false when the gap is no usual ratio.
func SplitRatio(before, after float64) (float64, bool) { return chart.SplitRatio(before, after) }

// After applies the splits and groupings of each class since the count. A
// gap of no usual ratio leaves the count unverified.
func (s ShareCount) After(ordinary, preferred []PriceGap) ShareCount {
	apply := func(n int64, gaps []PriceGap) int64 {
		for _, g := range gaps {
			if !g.Date.After(s.End) {
				continue
			}
			r, ok := SplitRatio(g.Before, g.After)
			if !ok {
				s.Verified = false
				continue
			}
			n = int64(math.Round(float64(n) * r))
			s.Split = true
		}
		return n
	}
	s.Ordinary, s.Preferred = apply(s.Ordinary, ordinary), apply(s.Preferred, preferred)
	return s
}

// Some companies file their count in thousands, and some change the unit
// from one filing to the next. A count agrees with a unit when it lies
// within half and double of the profit divided by the profit per share.
const unitTolerance = 2

func agrees(ratio float64) bool { return ratio >= 1/float64(unitTolerance) && ratio <= unitTolerance }

func outstanding(c Capital) (int64, int64) {
	return c.Ordinary - c.TreasuryOrdinary, c.Preferred - c.TreasuryPreferred
}

// SharesFrom returns the latest count of the shares outstanding in units.
// The unit is decided on the count of the end of the latest full year whose
// profit and profit per share have the same sign, both of that year, and is
// then followed through each later count: a change of about a thousand times
// between two counts is a change of unit.
func SharesFrom(flows []Flow, capital []Capital) ShareCount {
	counts := slices.Clone(capital)
	slices.SortStableFunc(counts, func(a, b Capital) int { return a.End.Compare(b.End) })
	if len(counts) == 0 {
		return ShareCount{}
	}
	last := counts[len(counts)-1]
	raw := ShareCount{End: last.End}
	raw.Ordinary, raw.Preferred = outstanding(last)
	years := slices.Clone(flows)
	slices.SortFunc(years, func(a, b Flow) int { return b.End.Compare(a.End) })
	base, factor := -1, int64(0)
	for _, y := range years {
		if !y.FullYear() || y.EPS == 0 || y.ControllerIncome == 0 || (y.EPS > 0) != (y.ControllerIncome > 0) {
			continue
		}
		implied := float64(y.ControllerIncome) / y.EPS
		for i, c := range counts {
			on, pn := outstanding(c)
			if !c.End.Equal(y.End) || on+pn <= 0 {
				continue
			}
			switch ratio := float64(on+pn) / implied; {
			case agrees(ratio):
				base, factor = i, 1
			case agrees(1000 * ratio):
				base, factor = i, 1000
			}
		}
		if base >= 0 {
			break
		}
	}
	if base < 0 {
		return raw
	}
	on, pn := outstanding(counts[base])
	prev := float64(on+pn) * float64(factor)
	jump := false
	for _, c := range counts[base+1:] {
		on, pn := outstanding(c)
		if on+pn <= 0 {
			continue
		}
		change := float64(on+pn) * float64(factor) / prev
		switch {
		case change >= 500 && change <= 2000 && factor == 1000:
			factor = 1
		case change >= 1.0/2000 && change <= 1.0/500 && factor == 1:
			factor = 1000
		case change < 0.5 || change > 2:
			jump = true
		}
		prev = float64(on+pn) * float64(factor)
	}
	return ShareCount{End: last.End, Ordinary: raw.Ordinary * factor, Preferred: raw.Preferred * factor, Verified: true, Jump: jump}
}

// Trailing returns the last twelve months: the latest full year, or the
// months of the latest flow added to the year before them, less the same
// months a year earlier. It returns false without any full year.
func Trailing(flows []Flow) (Flow, bool) {
	var year *Flow
	for i := range flows {
		if flows[i].FullYear() && (year == nil || flows[i].End.After(year.End)) {
			year = &flows[i]
		}
	}
	if year == nil {
		return Flow{}, false
	}
	find := func(start, end time.Time) *Flow {
		for i := range flows {
			if flows[i].Start.Equal(start) && flows[i].End.Equal(end) {
				return &flows[i]
			}
		}
		return nil
	}
	best := *year
	for _, f := range flows {
		// A part of a year that starts with the year after the full one.
		if f.FullYear() || !f.Start.Equal(year.End.AddDate(0, 0, 1)) || !f.End.After(best.End) {
			continue
		}
		before := find(f.Start.AddDate(-1, 0, 0), f.End.AddDate(-1, 0, 0))
		if before == nil {
			continue
		}
		best = year.plus(f, 1).plus(*before, -1)
		best.Start, best.End, best.EPS = f.End.AddDate(-1, 0, 1), f.End, 0
	}
	return best, true
}

// Criterion is one of the six filters.
type Criterion string

// The criteria.
const (
	DividendYield   Criterion = "dividend_yield"
	PriceEarnings   Criterion = "price_earnings"
	ReturnOnEquity  Criterion = "return_on_equity"
	NetMargin       Criterion = "net_margin"
	NetDebtToEBITDA Criterion = "net_debt_to_ebitda"
	ProfitGrowth    Criterion = "profit_growth"
)

// Criteria returns the criteria in the order they are shown.
func Criteria() []Criterion {
	return []Criterion{DividendYield, PriceEarnings, ReturnOnEquity, NetMargin, NetDebtToEBITDA, ProfitGrowth}
}

// Status tells how a company fares on a criterion.
type Status string

// The states.
const (
	Pass Status = "pass"
	Fail Status = "fail"
	// Unknown means that the data does not decide, and a person must check.
	Unknown Status = "unknown"
	// NotApplicable means that the criterion makes no sense for the company.
	NotApplicable Status = "not_applicable"
)

// Metric is the value of a criterion and how it compares to the threshold.
type Metric struct {
	Value  *float64
	Status Status
}

// Thresholds are the limits of the criteria.
type Thresholds struct {
	MinDividendYield float64
	MinPriceEarnings float64
	MaxPriceEarnings float64
	MinROE           float64
	MinNetMargin     float64
	MaxNetDebt       float64
	MinGrowth        float64
	// GrowthYears is the span of the profit growth.
	GrowthYears int
}

// DefaultThresholds returns the thresholds of the method.
func DefaultThresholds() Thresholds {
	return Thresholds{MinDividendYield: 0.06, MinPriceEarnings: 3, MaxPriceEarnings: 15, MinROE: 0.12, MinNetMargin: 0.10,
		MaxNetDebt: 3, MinGrowth: 0, GrowthYears: 5}
}

// Inputs is what a company is evaluated on.
type Inputs struct {
	Company Company
	// Flows are all periods filed, annual and parts of years.
	Flows   []Flow
	Balance Balance
	// Shares outstanding and last closes, by class.
	Shares map[Class]int64
	Prices map[Class]float64
}

// Evaluation is the result of a company.
type Evaluation struct {
	Metrics map[Criterion]Metric
	// Score counts the criteria passed, out of those that apply.
	Score      int
	Applicable int
	MarketCap  *float64
	// Trailing is the twelve months behind the metrics, and AsOf their end.
	Trailing Flow
	AsOf     time.Time
	// TrailingYield is the dividend yield of the last twelve months; the
	// criterion takes the average of five years. Payout is the share of the
	// profit paid out, over the twelve months and over five years.
	TrailingYield *float64
	Payout        *float64
	Payout5y      *float64
	// PriceEarnings5y is the market value over the average profit of five
	// years, and PriceToBook over the equity of the shareholders.
	PriceEarnings5y *float64
	PriceToBook     *float64
	// Flags warn of numbers that may not repeat.
	Flags []Flag
}

// Flag warns that a number rests on something unusual.
type Flag string

// The flags.
const (
	// DividendMayNotRepeat: the twelve months paid much more than the
	// average of five years, or more than the profit.
	DividendMayNotRepeat Flag = "dividend_may_not_repeat"
	// ShortHistory: fewer than three years of dividends are known, so the
	// yield is of the twelve months.
	ShortHistory Flag = "short_history"
	// UnusualProfit: the profit of the twelve months is more than twice the
	// median of five years, as with a sale of assets.
	UnusualProfit Flag = "unusual_profit"
)

// The rules of recurrence.
const (
	historyYears    = 5
	minHistoryYears = 3
	extraordinary   = 1.5
	unusualProfit   = 2.0
)

// history holds the full calendar years with a statement of value added,
// the latest last, at most historyYears.
type history struct {
	dividends []float64
	incomes   []float64
}

func historyOf(flows []Flow) history {
	years := map[int]Flow{}
	for _, f := range flows {
		if f.FullYear() && f.End.Month() == time.December && f.ValueAdded {
			years[f.End.Year()] = f
		}
	}
	keys := make([]int, 0, len(years))
	for y := range years {
		keys = append(keys, y)
	}
	slices.Sort(keys)
	if len(keys) > historyYears {
		keys = keys[len(keys)-historyYears:]
	}
	var h history
	for _, y := range keys {
		h.dividends = append(h.dividends, float64(years[y].InterestOnEquity+years[y].Dividends))
		h.incomes = append(h.incomes, float64(years[y].ControllerIncome))
	}
	return h
}

func mean(v []float64) float64 {
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v))
}

func median(v []float64) float64 {
	s := slices.Sorted(slices.Values(v))
	if n := len(s); n%2 == 1 {
		return s[n/2]
	} else {
		return (s[n/2-1] + s[n/2]) / 2
	}
}

// Evaluate applies the criteria.
func Evaluate(in Inputs, th Thresholds) Evaluation {
	e := Evaluation{Metrics: map[Criterion]Metric{}}
	ttm, ok := Trailing(in.Flows)
	e.Trailing, e.AsOf = ttm, ttm.End
	e.MarketCap = marketCap(in.Shares, in.Prices)
	set := func(c Criterion, value *float64, pass func(float64) bool) {
		switch {
		case value == nil:
			e.Metrics[c] = Metric{Status: Unknown}
		case pass(*value):
			e.Metrics[c] = Metric{Value: value, Status: Pass}
		default:
			e.Metrics[c] = Metric{Value: value, Status: Fail}
		}
	}
	ratio := func(a, b float64) *float64 {
		if !ok || b == 0 {
			return nil
		}
		return new(a / b)
	}
	var capValue float64
	if e.MarketCap != nil {
		capValue = *e.MarketCap
	}
	known := e.MarketCap != nil && ok
	h := historyOf(in.Flows)
	long := len(h.dividends) >= minHistoryYears
	paid := float64(ttm.InterestOnEquity + ttm.Dividends)
	e.TrailingYield = when(known && ttm.ValueAdded, ratio(paid, capValue))
	// The criterion takes the dividends of an ordinary year: the average of
	// five, when three are known at least, the last twelve months among them.
	recurring := e.TrailingYield
	if long && ttm.ValueAdded {
		recurring = when(known, ratio(mean(h.dividends), capValue))
	}
	set(DividendYield, recurring, func(v float64) bool { return v > th.MinDividendYield })
	if ttm.ValueAdded && ttm.ControllerIncome > 0 {
		e.Payout = ratio(paid, float64(ttm.ControllerIncome))
	}
	if long {
		if sum := mean(h.incomes); sum > 0 {
			e.Payout5y = ratio(mean(h.dividends), sum)
			e.PriceEarnings5y = when(known, ratio(capValue, sum))
		}
		if m := median(h.incomes); m > 0 && ok && float64(ttm.ControllerIncome) > unusualProfit*m {
			e.Flags = append(e.Flags, UnusualProfit)
		}
	}
	switch {
	case !ok || !ttm.ValueAdded || paid <= 0:
	case !long:
		e.Flags = append(e.Flags, ShortHistory)
	case paid > extraordinary*mean(h.dividends) || ttm.ControllerIncome <= 0 || paid > float64(ttm.ControllerIncome):
		e.Flags = append(e.Flags, DividendMayNotRepeat)
	}
	set(PriceEarnings, when(known, ratio(capValue, float64(ttm.ControllerIncome))),
		func(v float64) bool { return v >= th.MinPriceEarnings && v <= th.MaxPriceEarnings })
	equity := in.Balance.Equity - in.Balance.Minority
	e.PriceToBook = when(known && equity > 0, ratio(capValue, float64(equity)))
	set(ReturnOnEquity, when(equity > 0, ratio(float64(ttm.ControllerIncome), float64(equity))),
		func(v float64) bool { return v >= th.MinROE })
	if in.Company.Financial() {
		e.Metrics[NetMargin] = Metric{Status: NotApplicable}
		e.Metrics[NetDebtToEBITDA] = Metric{Status: NotApplicable}
	} else {
		set(NetMargin, when(ttm.Revenue > 0, ratio(float64(ttm.NetIncome), float64(ttm.Revenue))), func(v float64) bool { return v >= th.MinNetMargin })
		ebitda := ttm.EBIT - ttm.DandA // DandA is negative
		debt := in.Balance.ShortDebt + in.Balance.LongDebt - in.Balance.Cash - in.Balance.Investments
		set(NetDebtToEBITDA, when(ttm.ValueAdded && ebitda > 0, ratio(float64(debt), float64(ebitda))), func(v float64) bool { return v < th.MaxNetDebt })
	}
	set(ProfitGrowth, growth(in.Flows, th.GrowthYears), func(v float64) bool { return v > th.MinGrowth })
	for _, m := range e.Metrics {
		if m.Status != NotApplicable {
			e.Applicable++
		}
		if m.Status == Pass {
			e.Score++
		}
	}
	return e
}

func when(ok bool, v *float64) *float64 {
	if !ok {
		return nil
	}
	return v
}

// marketCap prices each class at its close, or at the close of the other
// class when it has none.
func marketCap(shares map[Class]int64, prices map[Class]float64) *float64 {
	total := 0.0
	for _, class := range []Class{Ordinary, Preferred} {
		n := shares[class]
		if n <= 0 {
			continue
		}
		price, ok := prices[class]
		if !ok {
			other := Preferred
			if class == Preferred {
				other = Ordinary
			}
			if price, ok = prices[other]; !ok {
				return nil
			}
		}
		total += float64(n) * price
	}
	if total <= 0 {
		return nil
	}
	return &total
}

// growth is the yearly growth of the profit of the shareholders over the
// years up to the last full year. It is unknown when a year is missing or
// the first is not a profit, and -1 when the last is not.
func growth(flows []Flow, years int) *float64 {
	byYear := map[int]Money{}
	last := 0
	for _, f := range flows {
		if f.FullYear() && f.End.Month() == time.December {
			byYear[f.End.Year()] = f.ControllerIncome
			last = max(last, f.End.Year())
		}
	}
	first, okFirst := byYear[last-years]
	final, okFinal := byYear[last]
	switch {
	case last == 0 || !okFirst || !okFinal || first <= 0:
		return nil
	case final <= 0:
		return new(-1.0)
	}
	return new(math.Pow(float64(final)/float64(first), 1/float64(years)) - 1)
}

// Without returns the evaluation with the score counted without the given
// criteria. Their metrics are kept, to be shown.
func (e Evaluation) Without(ignored ...Criterion) Evaluation {
	for _, c := range ignored {
		m, ok := e.Metrics[c]
		if !ok {
			continue
		}
		if m.Status != NotApplicable {
			e.Applicable--
		}
		if m.Status == Pass {
			e.Score--
		}
	}
	return e
}

// Meets tells whether the company passes each required criterion, or the
// criterion does not apply to it. When it does not, unknown tells that the
// first criterion that stopped it had no value to decide on.
func (e Evaluation) Meets(required []Criterion) (meets, unknown bool) {
	for _, c := range required {
		switch e.Metrics[c].Status {
		case Pass, NotApplicable:
		case Unknown:
			return false, true
		default:
			return false, false
		}
	}
	return true, false
}

// Tier sorts an evaluation by the criteria that apply and did not pass.
type Tier string

// The tiers. With all six criteria applying they are 6, 4 or 5, and 3 or less.
const (
	Top    Tier = "top"
	Decent Tier = "decent"
	Avoid  Tier = "avoid"
)

// tierOrder is the place of each tier, the best last.
var tierOrder = map[Tier]int{Avoid: 0, Decent: 1, Top: 2}

// AtLeast tells whether the tier is as good as another.
func (t Tier) AtLeast(o Tier) bool { return tierOrder[t] >= tierOrder[o] }

// Tier is top when no criterion that applies was missed, decent when one or
// two were, and avoid otherwise or when none applies.
func (e Evaluation) Tier() Tier {
	missed := e.Applicable - e.Score
	switch {
	case e.Applicable == 0 || missed > 2:
		return Avoid
	case missed == 0:
		return Top
	}
	return Decent
}

// rankedBy tells whether a higher value ranks better.
var rankedBy = map[Criterion]bool{DividendYield: true, ReturnOnEquity: true, NetMargin: true, PriceEarnings: false, NetDebtToEBITDA: false}

// Rank returns, for each evaluation, the sum of its positions on dividend
// yield, margin and return on equity (higher first) and on price to earnings
// and net debt to EBITDA (lower first). A missing value counts as last. The
// lowest sum is the best. Ignored criteria are left out of the sum.
func Rank(evals []Evaluation, ignored ...Criterion) []int {
	sums := make([]int, len(evals))
	for c, higher := range rankedBy {
		if slices.Contains(ignored, c) {
			continue
		}
		order := make([]int, 0, len(evals))
		for i, e := range evals {
			if e.Metrics[c].Value != nil {
				order = append(order, i)
			}
		}
		slices.SortStableFunc(order, func(a, b int) int {
			x, y := *evals[a].Metrics[c].Value, *evals[b].Metrics[c].Value
			if higher {
				return cmp.Compare(y, x)
			}
			return cmp.Compare(x, y)
		})
		position := map[int]int{}
		for p, i := range order {
			position[i] = p + 1
		}
		for i := range evals {
			if p, ok := position[i]; ok {
				sums[i] += p
			} else {
				sums[i] += len(evals)
			}
		}
	}
	return sums
}

// Filing is the document that a value came from. A later filing restates the
// periods of earlier ones, and a higher version corrects the same filing.
type Filing struct {
	CVMCode  string
	FiledFor time.Time
	Version  int
	// Scale is the unit the filer stated for its amounts, MIL or UNIDADE.
	Scale string
}

// Newer reports whether the filing replaces another.
func (f Filing) Newer(o Filing) bool {
	if c := f.FiledFor.Compare(o.FiledFor); c != 0 {
		return c > 0
	}
	return f.Version >= o.Version
}

// Filed is a value with its filing.
type Filed[T any] struct {
	Value T
	Filing
}

// Statements is what an archive of yearly or quarterly statements holds.
type Statements struct {
	Flows    []Filed[Flow]
	Balances []Filed[Balance]
	Capital  []Filed[Capital]
	// Releases tell when each period was made public.
	Releases []Release
}

// ErrNotPublished means that the CVM has no such archive yet.
var ErrNotPublished = errors.New("fundamentals: archive not published")

// ErrUnknownCompany means that no company with statements lists the ticker.
var ErrUnknownCompany = errors.New("fundamentals: no company lists the ticker")
