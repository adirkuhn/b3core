package main

import (
	"encoding/json"
	"io"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/fundamentals"
)

// Flags of the audit. Each names something that the screener cannot read or
// that suggests a wrong account mapping.
const (
	flagNoListing       = "no_listing"          // statements, but no share on the exchange in the FCA
	flagNoStatements    = "no_statements"       // listed, but nothing read
	flagIndividual      = "individual"          // only individual statements: no subsidiaries
	flagNoFullYear      = "no_full_year"        // no twelve months filed
	flagNoBalance       = "no_balance"          // no balance sheet
	flagNoCapital       = "no_capital"          // no share count
	flagNoEPS           = "no_eps"              // the last full year has no profit per share
	flagSharesUnchecked = "shares_unverified"   // the unit of the count could not be checked: no market value
	flagSharesScaled    = "shares_scaled"       // the count was in thousands
	flagSharesJump      = "shares_jump"         // the count changed more than half or double between filings
	flagNoRevenue       = "no_revenue"          // revenue zero or negative, outside the financial sector
	flagNoEBIT          = "no_ebit"             // EBIT zero, outside the financial sector
	flagNoController    = "no_controller"       // profit without the share of the controller
	flagNoValueAdded    = "no_value_added"      // the last full year has no statement of value added
	flagNoEquity        = "equity_not_positive" // equity of the shareholders zero or negative
	flagNoDebtNoCash    = "no_debt_no_cash"     // neither cash nor loans, outside the financial sector
	flagStaleQuarter    = "no_recent_quarter"   // the trailing months end more than six months before the newest filing
	flagScaleMismatch   = "scale_mismatch"      // the filings state different scales: one may be wrong
)

type audited struct {
	CNPJ      string   `json:"cnpj"`
	Name      string   `json:"name,omitempty"`
	Sector    string   `json:"sector,omitempty"`
	Tickers   []string `json:"tickers,omitempty"`
	Financial bool     `json:"financial"`
	Basis     string   `json:"basis,omitempty"`
	AsOf      string   `json:"as_of,omitempty"`
	// SharesRatio is the count at the end of the last usable full year over
	// profit / EPS of that year, after the unit was decided: near 1 is right.
	SharesRatio float64  `json:"shares_ratio,omitempty"`
	Shares      int64    `json:"shares,omitempty"`
	Flags       []string `json:"flags"`
}

type auditSummary struct {
	Companies int            `json:"companies"`
	Clean     int            `json:"clean"`
	Flags     map[string]int `json:"flags"`
}

type companyFilings struct {
	flows    []fundamentals.Flow
	balances []fundamentals.Balance
	capital  []fundamentals.Capital
	scales   map[string]bool
}

// audit checks every company of the archives and writes one JSON line for
// each company with a flag, then a summary line. With listedOnly, companies
// without a share on the exchange are left out, as the screener leaves them.
func audit(w io.Writer, s fundamentals.Statements, companies []fundamentals.Company, listedOnly bool) error {
	byCNPJ := map[string]*companyFilings{}
	get := func(cnpj string) *companyFilings {
		if byCNPJ[cnpj] == nil {
			byCNPJ[cnpj] = &companyFilings{scales: map[string]bool{}}
		}
		return byCNPJ[cnpj]
	}
	for _, f := range latestByKey(s.Flows, func(f fundamentals.Flow) string {
		return f.CNPJ + string(f.Basis) + f.Start.String() + f.End.String()
	}) {
		c := get(f.Value.CNPJ)
		c.flows = append(c.flows, f.Value)
		if f.Scale != "" {
			c.scales[string(f.Value.Basis)+f.Scale] = true
		}
	}
	for _, b := range latestByKey(s.Balances, func(b fundamentals.Balance) string { return b.CNPJ + string(b.Basis) + b.End.String() }) {
		get(b.Value.CNPJ).balances = append(get(b.Value.CNPJ).balances, b.Value)
	}
	for _, c := range latestByKey(s.Capital, func(c fundamentals.Capital) string { return c.CNPJ + c.End.String() }) {
		get(c.Value.CNPJ).capital = append(get(c.Value.CNPJ).capital, c.Value)
	}
	registered := map[string]fundamentals.Company{}
	for _, c := range companies {
		registered[c.CNPJ] = c
		if len(c.Listings) > 0 {
			get(c.CNPJ)
		}
	}
	summary := auditSummary{Flags: map[string]int{}}
	cnpjs := make([]string, 0, len(byCNPJ))
	for cnpj := range byCNPJ {
		cnpjs = append(cnpjs, cnpj)
	}
	slices.Sort(cnpjs)
	e := json.NewEncoder(w)
	for _, cnpj := range cnpjs {
		a := &audited{CNPJ: cnpj}
		if c, ok := registered[cnpj]; ok {
			a.Name, a.Sector, a.Financial = c.Name, c.Sector, c.Financial()
			for _, l := range c.Listings {
				a.Tickers = append(a.Tickers, l.Ticker)
			}
		}
		if len(companies) > 0 && len(a.Tickers) == 0 {
			if listedOnly {
				continue
			}
			a.flag(flagNoListing)
		}
		check(a, byCNPJ[cnpj])
		summary.Companies++
		if len(a.Flags) == 0 {
			summary.Clean++
			continue
		}
		for _, f := range a.Flags {
			summary.Flags[f]++
		}
		if err := e.Encode(a); err != nil {
			return err
		}
	}
	return e.Encode(map[string]auditSummary{"summary": summary})
}

func (a *audited) flag(f string) { a.Flags = append(a.Flags, f) }

func check(a *audited, c *companyFilings) {
	if len(c.flows)+len(c.balances)+len(c.capital) == 0 {
		a.flag(flagNoStatements)
		return
	}
	flows, balances, basis := fundamentals.OneBasis(c.flows, c.balances)
	a.Basis = string(basis)
	if basis == fundamentals.Individual && len(flows)+len(balances) > 0 {
		a.flag(flagIndividual)
	}
	if c.scales[string(basis)+"MIL"] && c.scales[string(basis)+"UNIDADE"] {
		a.flag(flagScaleMismatch)
	}
	var year *fundamentals.Flow
	var newest time.Time
	for i, f := range flows {
		if f.FullYear() && (year == nil || f.End.After(year.End)) {
			year = &flows[i]
		}
		if f.End.After(newest) {
			newest = f.End
		}
	}
	ttm, ok := fundamentals.Trailing(flows)
	if !ok {
		a.flag(flagNoFullYear)
	} else {
		a.AsOf = ttm.End.Format(time.DateOnly)
		if newest.Sub(ttm.End) > 183*24*time.Hour {
			a.flag(flagStaleQuarter)
		}
		if ttm.NetIncome != 0 && ttm.ControllerIncome == 0 {
			a.flag(flagNoController)
		}
		if !a.Financial && ttm.Revenue <= 0 {
			a.flag(flagNoRevenue)
		}
		if !a.Financial && ttm.EBIT == 0 {
			a.flag(flagNoEBIT)
		}
	}
	if year != nil {
		if year.EPS == 0 && year.ControllerIncome != 0 {
			a.flag(flagNoEPS)
		}
		if !year.ValueAdded {
			a.flag(flagNoValueAdded)
		}
	}
	var balance *fundamentals.Balance
	for i, b := range balances {
		if balance == nil || b.End.After(balance.End) {
			balance = &balances[i]
		}
	}
	if balance == nil {
		a.flag(flagNoBalance)
	} else {
		if balance.Equity-balance.Minority <= 0 {
			a.flag(flagNoEquity)
		}
		if !a.Financial && balance.Cash == 0 && balance.Investments == 0 && balance.ShortDebt == 0 && balance.LongDebt == 0 {
			a.flag(flagNoDebtNoCash)
		}
	}
	if len(c.capital) == 0 {
		a.flag(flagNoCapital)
		return
	}
	shares := fundamentals.SharesFrom(flows, c.capital)
	a.Shares = shares.Ordinary + shares.Preferred
	if !shares.Verified {
		a.flag(flagSharesUnchecked)
		return
	}
	if shares.Jump {
		a.flag(flagSharesJump)
	}
	var last fundamentals.Capital
	for _, k := range c.capital {
		if k.End.After(last.End) {
			last = k
		}
	}
	filed := last.Ordinary - last.TreasuryOrdinary + last.Preferred - last.TreasuryPreferred
	if a.Shares > filed {
		a.flag(flagSharesScaled)
	}
	a.SharesRatio = ratioAtYearEnd(flows, c.capital)
}

// ratioAtYearEnd compares the count of the latest usable year end, in the
// unit that SharesFrom decided, with profit / EPS of that year.
func ratioAtYearEnd(flows []fundamentals.Flow, capital []fundamentals.Capital) float64 {
	years := slices.Clone(flows)
	slices.SortFunc(years, func(a, b fundamentals.Flow) int { return b.End.Compare(a.End) })
	for _, y := range years {
		if !y.FullYear() || y.EPS == 0 || y.ControllerIncome == 0 || (y.EPS > 0) != (y.ControllerIncome > 0) {
			continue
		}
		var upTo []fundamentals.Capital
		for _, k := range capital {
			if !k.End.After(y.End) {
				upTo = append(upTo, k)
			}
		}
		s := fundamentals.SharesFrom([]fundamentals.Flow{y}, upTo)
		if s.Verified && s.End.Equal(y.End) {
			return float64(s.Ordinary+s.Preferred) / (float64(y.ControllerIncome) / y.EPS)
		}
	}
	return 0
}

// latestByKey keeps, of the values with the same key, the newest filing.
func latestByKey[T any](values []fundamentals.Filed[T], key func(T) string) []fundamentals.Filed[T] {
	best := map[string]fundamentals.Filed[T]{}
	order := []string{}
	for _, v := range values {
		k := key(v.Value)
		old, ok := best[k]
		if !ok {
			order = append(order, k)
		}
		if !ok || v.Newer(old.Filing) {
			best[k] = v
		}
	}
	out := make([]fundamentals.Filed[T], 0, len(order))
	for _, k := range order {
		out = append(out, best[k])
	}
	return out
}
