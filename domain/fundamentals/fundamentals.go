// Package fundamentals screens shares by the statements that companies file
// with the CVM: the six criteria, their score and the MGD rank.
package fundamentals

import (
	"cmp"
	"errors"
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

// Outstanding returns the shares outside the treasury. Some companies file
// their count in thousands without saying so: when the profit and the profit
// per share agree with a thousand times the count, and not with the count,
// the count is multiplied.
func (c Capital) Outstanding(controllerIncome Money, eps float64) (ordinary, preferred int64) {
	ordinary, preferred = c.Ordinary-c.TreasuryOrdinary, c.Preferred-c.TreasuryPreferred
	if eps <= 0 || controllerIncome <= 0 || ordinary+preferred <= 0 {
		return ordinary, preferred
	}
	implied := float64(controllerIncome) / eps
	near := func(n int64) bool { r := float64(n) / implied; return r > 0.7 && r < 1.3 }
	if !near(ordinary+preferred) && near(1000*(ordinary+preferred)) {
		return 1000 * ordinary, 1000 * preferred
	}
	return ordinary, preferred
}

// SharesOf returns the shares outstanding of a count, checked against the
// profit and the profit per share of the latest full year that states both.
// Both must come from one period: a twelve months' profit against the
// profit per share of a year would mistake a change of profit for a count
// in thousands.
func SharesOf(flows []Flow, c Capital) (ordinary, preferred int64) {
	var year *Flow
	for i, f := range flows {
		if f.FullYear() && f.EPS > 0 && f.ControllerIncome > 0 && (year == nil || f.End.After(year.End)) {
			year = &flows[i]
		}
	}
	if year == nil {
		return c.Outstanding(0, 0)
	}
	return c.Outstanding(year.ControllerIncome, year.EPS)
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
	set(DividendYield, when(known && ttm.ValueAdded, ratio(float64(ttm.InterestOnEquity+ttm.Dividends), capValue)),
		func(v float64) bool { return v > th.MinDividendYield })
	set(PriceEarnings, when(known, ratio(capValue, float64(ttm.ControllerIncome))),
		func(v float64) bool { return v >= th.MinPriceEarnings && v <= th.MaxPriceEarnings })
	equity := in.Balance.Equity - in.Balance.Minority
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

// rankedBy tells whether a higher value ranks better.
var rankedBy = map[Criterion]bool{DividendYield: true, ReturnOnEquity: true, NetMargin: true, PriceEarnings: false, NetDebtToEBITDA: false}

// Rank returns, for each evaluation, the sum of its positions on dividend
// yield, margin and return on equity (higher first) and on price to earnings
// and net debt to EBITDA (lower first). A missing value counts as last. The
// lowest sum is the best.
func Rank(evals []Evaluation) []int {
	sums := make([]int, len(evals))
	for c, higher := range rankedBy {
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
}

// ErrNotPublished means that the CVM has no such archive yet.
var ErrNotPublished = errors.New("fundamentals: archive not published")

// ErrUnknownCompany means that no company with statements lists the ticker.
var ErrUnknownCompany = errors.New("fundamentals: no company lists the ticker")
