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
	flagNoListing       = "no_listing"     // statements, but no share on the exchange in the FCA
	flagNoStatements    = "no_statements"  // listed, but nothing read
	flagNoFullYear      = "no_full_year"   // no twelve months filed
	flagNoBalance       = "no_balance"     // no balance sheet
	flagNoCapital       = "no_capital"     // no share count
	flagNoEPS           = "no_eps"         // the last full year has no profit per share
	flagSharesUnclear   = "shares_unclear" // the count agrees with the profit per share neither as filed nor in thousands
	flagSharesScaled    = "shares_scaled"  // the count was multiplied by a thousand
	flagNoRevenue       = "no_revenue"     // revenue zero or negative, outside the financial sector
	flagNoEBIT          = "no_ebit"        // EBIT zero, outside the financial sector
	flagNoControllerPay = "no_controller"  // profit without the share of the controller
	flagNoValueAdded    = "no_value_added" // the last full year has no statement of value added
	flagNoEquity        = "equity_not_positive"
	flagNoDebtNoCash    = "no_debt_no_cash"   // neither cash nor loans, outside the financial sector
	flagStaleQuarter    = "no_recent_quarter" // the trailing months end more than six months before the newest filing
)

type audited struct {
	CNPJ      string   `json:"cnpj"`
	Name      string   `json:"name,omitempty"`
	Sector    string   `json:"sector,omitempty"`
	Tickers   []string `json:"tickers,omitempty"`
	Financial bool     `json:"financial"`
	AsOf      string   `json:"as_of,omitempty"`
	// SharesRatio is the count over profit / EPS of the last full year: near 1
	// is right, near 0.001 is a count in thousands.
	SharesRatio float64  `json:"shares_ratio,omitempty"`
	Flags       []string `json:"flags"`
}

type auditSummary struct {
	Companies int            `json:"companies"`
	Clean     int            `json:"clean"`
	Flags     map[string]int `json:"flags"`
}

// audit checks every company of the archives and writes one JSON line for
// each company with a flag, then a summary line. With listedOnly, companies
// without a share on the exchange are left out, as the screener leaves them.
func audit(w io.Writer, s fundamentals.Statements, companies []fundamentals.Company, listedOnly bool) error {
	byCNPJ := map[string]*audited{}
	get := func(cnpj string) *audited {
		if byCNPJ[cnpj] == nil {
			byCNPJ[cnpj] = &audited{CNPJ: cnpj}
		}
		return byCNPJ[cnpj]
	}
	flows := map[string][]fundamentals.Flow{}
	balances := map[string][]fundamentals.Balance{}
	capital := map[string][]fundamentals.Capital{}
	for _, f := range latestByKey(s.Flows, func(f fundamentals.Flow) string { return f.CNPJ + f.Start.String() + f.End.String() }) {
		flows[f.CNPJ] = append(flows[f.CNPJ], f)
		get(f.CNPJ)
	}
	for _, b := range latestByKey(s.Balances, func(b fundamentals.Balance) string { return b.CNPJ + b.End.String() }) {
		balances[b.CNPJ] = append(balances[b.CNPJ], b)
		get(b.CNPJ)
	}
	for _, c := range latestByKey(s.Capital, func(c fundamentals.Capital) string { return c.CNPJ + c.End.String() }) {
		capital[c.CNPJ] = append(capital[c.CNPJ], c)
		get(c.CNPJ)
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
		a := byCNPJ[cnpj]
		c, known := registered[cnpj]
		if known {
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
		check(a, flows[cnpj], balances[cnpj], capital[cnpj])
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

func check(a *audited, flows []fundamentals.Flow, balances []fundamentals.Balance, capital []fundamentals.Capital) {
	if len(flows)+len(balances)+len(capital) == 0 {
		a.flag(flagNoStatements)
		return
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
			a.flag(flagNoControllerPay)
		}
		if !a.Financial && ttm.Revenue <= 0 {
			a.flag(flagNoRevenue)
		}
		if !a.Financial && ttm.EBIT == 0 {
			a.flag(flagNoEBIT)
		}
	}
	if year != nil {
		if year.EPS <= 0 && year.ControllerIncome > 0 {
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
	var last *fundamentals.Capital
	for i, c := range capital {
		if last == nil || c.End.After(last.End) {
			last = &capital[i]
		}
	}
	if last == nil {
		a.flag(flagNoCapital)
		return
	}
	filed := last.Ordinary - last.TreasuryOrdinary + last.Preferred - last.TreasuryPreferred
	on, pn := fundamentals.SharesOf(flows, *last)
	if on+pn > filed {
		a.flag(flagSharesScaled)
	}
	if year != nil && year.EPS > 0 && year.ControllerIncome > 0 && filed > 0 {
		a.SharesRatio = float64(on+pn) / (float64(year.ControllerIncome) / year.EPS)
		if a.SharesRatio < 0.7 || a.SharesRatio > 1.3 {
			a.flag(flagSharesUnclear)
		}
	}
}

// latestByKey keeps, of the values with the same key, the newest filing.
func latestByKey[T any](values []fundamentals.Filed[T], key func(T) string) []T {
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
	out := make([]T, 0, len(order))
	for _, k := range order {
		out = append(out, best[k].Value)
	}
	return out
}
