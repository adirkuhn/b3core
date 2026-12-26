// Package cvm reads the open data of the CVM: the statements that listed
// companies file (DFP yearly, ITR quarterly) and their register (FCA).
package cvm

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"

	"github.com/adirkuhn/b3core/domain/fundamentals"
)

var (
	// ErrNotAnArchive means that the file is not an export of the CVM.
	ErrNotAnArchive = errors.New("cvm: not an archive of the open data")
	// ErrTooBig means that a file of the archive expands beyond the limit.
	ErrTooBig = errors.New("cvm: file too big")
)

const (
	// maxEntry bounds one CSV of an archive; the largest read is about 60 MiB.
	maxEntry = 1 << 30
	maxLine  = 64 << 10
)

// filing identifies a document of a company.
type filing struct {
	cnpj     string
	filedFor time.Time
}

type account struct {
	name  string
	value float64
}

// period holds the accounts of one statement of one filing.
type period struct {
	cvm      string
	scale    string
	version  int
	start    time.Time
	end      time.Time
	accounts map[string]account
}

type periodKey struct {
	filing
	basis      fundamentals.Basis
	version    int
	start, end time.Time
}

// zero reports a statement whose accounts are all zero, as some companies
// file for a basis they do not use.
func (p *period) zero() bool {
	for _, a := range p.accounts {
		if a.value != 0 {
			return false
		}
	}
	return true
}

func (p *period) filing(key periodKey) fundamentals.Filing {
	return fundamentals.Filing{CVMCode: p.cvm, FiledFor: key.filedFor, Version: key.version, Scale: p.scale}
}

// maxDepth keeps the accounts down to 3.99.01.01; deeper ones are details.
const maxDepth = 4

// ReadStatements reads the income statements, statements of value added,
// balance sheets and share counts of an archive, consolidated and
// individual: companies without subsidiaries file only the latter. Of each
// filing only the highest version is kept, and statements of zeros are left
// out.
func ReadStatements(archive *zip.Reader) (fundamentals.Statements, error) {
	flows, balances := map[periodKey]*period{}, map[periodKey]*period{}
	latest := map[filing]int{}
	capital := map[filing]fundamentals.Filed[fundamentals.Capital]{}
	released := map[filing]time.Time{}
	for _, f := range archive.File {
		var err error
		switch {
		case strings.Contains(f.Name, "_DRE_con_"), strings.Contains(f.Name, "_DVA_con_"):
			err = readAccounts(f, fundamentals.Consolidated, flows, latest)
		case strings.Contains(f.Name, "_DRE_ind_"), strings.Contains(f.Name, "_DVA_ind_"):
			err = readAccounts(f, fundamentals.Individual, flows, latest)
		case strings.Contains(f.Name, "_BPA_con_"), strings.Contains(f.Name, "_BPP_con_"):
			err = readAccounts(f, fundamentals.Consolidated, balances, latest)
		case strings.Contains(f.Name, "_BPA_ind_"), strings.Contains(f.Name, "_BPP_ind_"):
			err = readAccounts(f, fundamentals.Individual, balances, latest)
		case strings.Contains(f.Name, "_composicao_capital_"):
			err = readCapital(f, capital)
		case indexName.MatchString(f.Name):
			err = readReleases(f, released)
		}
		if err != nil {
			return fundamentals.Statements{}, fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	var out fundamentals.Statements
	for key, p := range flows {
		if latest[key.filing] == key.version && !p.zero() {
			out.Flows = append(out.Flows, fundamentals.Filed[fundamentals.Flow]{Value: flowOf(key.cnpj, key.basis, p), Filing: p.filing(key)})
		}
	}
	for key, p := range balances {
		if latest[key.filing] == key.version && !p.zero() {
			out.Balances = append(out.Balances, fundamentals.Filed[fundamentals.Balance]{Value: balanceOf(key.cnpj, key.basis, p), Filing: p.filing(key)})
		}
	}
	for _, c := range capital {
		out.Capital = append(out.Capital, c)
	}
	for key, received := range released {
		out.Releases = append(out.Releases, fundamentals.Release{CNPJ: key.cnpj, PeriodEnd: key.filedFor, Received: received})
	}
	return out, nil
}

// indexName is the list of the documents of an archive, with the day the CVM
// received each.
var (
	indexName = regexp.MustCompile(`^(dfp|itr)_cia_aberta_[0-9]{4}\.csv$`)
	cnpjOf    = regexp.MustCompile(`^[0-9]{2}\.[0-9]{3}\.[0-9]{3}/[0-9]{4}-[0-9]{2}$`)
)

// readReleases keeps the first day each period of a company was received:
// the day its results were made public. Later versions correct them.
func readReleases(f *zip.File, released map[filing]time.Time) error {
	return readCSV(f, func(row func(string) string) {
		cnpj := row("CNPJ_CIA")
		period, okPeriod := parseDate(row("DT_REFER"))
		received, okReceived := parseDate(row("DT_RECEB"))
		if !cnpjOf.MatchString(cnpj) || !okPeriod || !okReceived {
			return
		}
		key := filing{cnpj, period}
		if first, ok := released[key]; !ok || received.Before(first) {
			released[key] = received
		}
	})
}

func readAccounts(f *zip.File, basis fundamentals.Basis, periods map[periodKey]*period, latest map[filing]int) error {
	return readCSV(f, func(row func(string) string) {
		code := row("CD_CONTA")
		if strings.Count(code, ".")+1 > maxDepth || row("MOEDA") != "REAL" {
			return
		}
		filedFor, okFiled := parseDate(row("DT_REFER"))
		end, okEnd := parseDate(row("DT_FIM_EXERC"))
		version, err := strconv.Atoi(row("VERSAO"))
		value, okValue := amount(row("VL_CONTA"), row("ESCALA_MOEDA"), code)
		if !okFiled || !okEnd || err != nil || !okValue {
			return
		}
		start, _ := parseDate(row("DT_INI_EXERC")) // zero for a balance sheet
		key := periodKey{filing{row("CNPJ_CIA"), filedFor}, basis, version, start, end}
		p := periods[key]
		if p == nil {
			p = &period{cvm: row("CD_CVM"), scale: row("ESCALA_MOEDA"), version: version, start: start, end: end, accounts: map[string]account{}}
			periods[key] = p
		}
		p.accounts[code] = account{row("DS_CONTA"), value}
		latest[key.filing] = max(latest[key.filing], version)
	})
}

// amount scales a value to reais, except the profit per share.
func amount(text, scale, code string) (float64, bool) {
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if strings.HasPrefix(code, "3.99") {
		return v, true
	}
	switch scale {
	case "MIL":
		return v * 1000, true
	case "UNIDADE":
		return v, true
	}
	return 0, false
}

func readCapital(f *zip.File, capital map[filing]fundamentals.Filed[fundamentals.Capital]) error {
	return readCSV(f, func(row func(string) string) {
		filedFor, ok := parseDate(row("DT_REFER"))
		version, err := strconv.Atoi(row("VERSAO"))
		if !ok || err != nil {
			return
		}
		counts := make([]int64, 4)
		for i, column := range []string{"QT_ACAO_ORDIN_CAP_INTEGR", "QT_ACAO_PREF_CAP_INTEGR", "QT_ACAO_ORDIN_TESOURO", "QT_ACAO_PREF_TESOURO"} {
			n, err := strconv.ParseInt(row(column), 10, 64)
			if err != nil || n < 0 {
				return
			}
			counts[i] = n
		}
		key := filing{row("CNPJ_CIA"), filedFor}
		if old, ok := capital[key]; ok && old.Version >= version {
			return
		}
		capital[key] = fundamentals.Filed[fundamentals.Capital]{Filing: fundamentals.Filing{FiledFor: filedFor, Version: version}, Value: fundamentals.Capital{
			CNPJ: key.cnpj, End: filedFor, Ordinary: counts[0], Preferred: counts[1], TreasuryOrdinary: counts[2], TreasuryPreferred: counts[3]}}
	})
}

var topLevel = regexp.MustCompile(`^[0-9]\.[0-9]{2}$`)

// money rounds to whole reais.
func money(v float64) fundamentals.Money { return fundamentals.Money(math.Round(v)) }

// find returns the account at a code whose name starts as given.
func (p *period) find(code, prefix string) float64 {
	if a, ok := p.accounts[code]; ok && strings.HasPrefix(strings.ToLower(a.name), strings.ToLower(prefix)) {
		return a.value
	}
	return 0
}

// named returns the first top account whose name contains a text, and its code.
func (p *period) named(parent, text string, top bool) (string, float64, bool) {
	best := ""
	for code, a := range p.accounts {
		if !strings.HasPrefix(code, parent+".") || top && !topLevel.MatchString(code) {
			continue
		}
		if strings.Contains(strings.ToLower(a.name), strings.ToLower(text)) && (best == "" || code < best) {
			best = code
		}
	}
	if best == "" {
		return "", 0, false
	}
	return best, p.accounts[best].value, true
}

// child returns the direct child of a code whose name contains a text.
func (p *period) child(parent, text string) float64 {
	for code, a := range p.accounts {
		if strings.HasPrefix(code, parent+".") && strings.Count(code, ".") == strings.Count(parent, ".")+1 &&
			strings.Contains(strings.ToLower(a.name), strings.ToLower(text)) {
			return a.value
		}
	}
	return 0
}

func flowOf(cnpj string, basis fundamentals.Basis, p *period) fundamentals.Flow {
	f := fundamentals.Flow{CNPJ: cnpj, Basis: basis, Start: p.start, End: p.end,
		Revenue: money(p.find("3.01", "")),
		EBIT:    money(p.find("3.05", "Resultado Antes do Resultado Financeiro")),
		EPS:     p.eps()}
	// The profit of the period sits at 3.11 for most companies and elsewhere
	// for banks and insurers; its first child is the share of the controller.
	// Individual statements name it without "consolidado" and have no share
	// of minorities.
	code, v, ok := p.named("3", "consolidado do período", true)
	if !ok {
		code, v, ok = p.named("3", "do período", true)
	}
	if ok {
		f.NetIncome, f.ControllerIncome = money(v), money(p.child(code, "controladora"))
		// Some filers leave both shares blank: the whole profit is the controller's.
		if f.ControllerIncome == 0 && p.child(code, "não controladores") == 0 {
			f.ControllerIncome = f.NetIncome
		}
	}
	for code := range p.accounts {
		if strings.HasPrefix(code, "7.") {
			f.ValueAdded = true
			break
		}
	}
	if code, _, ok := p.named("7", "remuneração de capitais próprios", false); ok {
		f.InterestOnEquity = money(p.child(code, "juros sobre o capital próprio"))
		f.Dividends = money(p.child(code, "dividendos"))
	}
	if _, v, ok := p.named("7", "depreciação, amortização", false); ok {
		f.DandA = money(v)
	}
	return f
}

// eps returns the basic profit per ordinary share: the first line under
// 3.99.01 named ON that is not zero, else the first line under 3.99 that is
// not zero. Some companies put the classes in another order, and some file
// only the total.
func (p *period) eps() float64 {
	codes := make([]string, 0)
	for code := range p.accounts {
		if code == "3.99" || strings.HasPrefix(code, "3.99.") {
			codes = append(codes, code)
		}
	}
	slices.Sort(codes)
	for _, code := range codes {
		a := p.accounts[code]
		if strings.HasPrefix(code, "3.99.01.") && a.value != 0 && strings.HasPrefix(strings.ToUpper(strings.TrimSpace(a.name)), "ON") {
			return a.value
		}
	}
	for _, code := range codes {
		if v := p.accounts[code].value; v != 0 {
			return v
		}
	}
	return 0
}

func balanceOf(cnpj string, basis fundamentals.Basis, p *period) fundamentals.Balance {
	b := fundamentals.Balance{CNPJ: cnpj, Basis: basis, End: p.end,
		Cash:        money(p.find("1.01.01", "Caixa e Equivalentes")),
		Investments: money(p.find("1.01.02", "Aplicações Financeiras")),
		ShortDebt:   money(p.find("2.01.04", "Empréstimos e Financiamentos")),
		LongDebt:    money(p.find("2.02.01", "Empréstimos e Financiamentos"))}
	if code, v, ok := p.named("2", "patrimônio líquido", true); ok {
		b.Equity, b.Minority = money(v), money(p.child(code, "não controladores"))
	}
	return b
}

func parseDate(text string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, text)
	return d, err == nil
}

// readCSV reads a CSV of the CVM: latin-1, separated by semicolons, without
// quoting. Rows with another number of columns than the header are skipped.
func readCSV(f *zip.File, each func(row func(column string) string)) error {
	if f.UncompressedSize64 > maxEntry {
		return ErrTooBig
	}
	r, err := f.Open()
	if err != nil {
		return ErrNotAnArchive
	}
	defer func() { _ = r.Close() }()
	lines := bufio.NewScanner(charmap.ISO8859_1.NewDecoder().Reader(io.LimitReader(r, maxEntry)))
	lines.Buffer(make([]byte, maxLine), maxLine)
	var header map[string]int
	var fields []string
	row := func(column string) string {
		if i, ok := header[column]; ok {
			return strings.TrimSpace(fields[i])
		}
		return ""
	}
	for lines.Scan() {
		fields = strings.Split(strings.TrimSuffix(lines.Text(), "\r"), ";")
		if header == nil {
			header = map[string]int{}
			for i, name := range fields {
				header[strings.TrimPrefix(strings.TrimSpace(name), "\ufeff")] = i
			}
			continue
		}
		if len(fields) == len(header) {
			each(row)
		}
	}
	if err := lines.Err(); err != nil {
		return fmt.Errorf("%w: %w", ErrNotAnArchive, err)
	}
	return nil
}
