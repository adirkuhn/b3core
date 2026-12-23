package investor

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/portfolio"
)

// headerRows is how far down the header is looked for.
const headerRows = 10

// The columns, by their normalised headers.
var (
	tradeColumns    = []string{"data do negocio", "tipo de movimentacao", "mercado", "codigo de negociacao", "quantidade", "preco"}
	movementColumns = []string{"entrada/saida", "data", "movimentacao", "produto", "quantidade", "preco unitario", "valor da operacao"}
)

var (
	shareTicker = regexp.MustCompile(`^[A-Z0-9]{4}[0-9]{1,2}$`)
	// fractional is the ticker of the odd-lot market: the share with an F.
	fractional = regexp.MustCompile(`^([A-Z0-9]{4}[0-9]{1,2})F$`)
)

// Parse reads an export of the investor area of B3. It returns the errors
// of the package for a file that is not a workbook, and
// portfolio.ErrUnknownFile for one with other columns.
func Parse(content []byte) (portfolio.Export, error) {
	rows, err := readSheet(content)
	if err != nil {
		return portfolio.Export{}, err
	}
	for i := 0; i < len(rows) && i < headerRows; i++ {
		if at, ok := columns(rows[i], tradeColumns); ok {
			return parseRows(portfolio.Trades, rows, i, at, tradeLine), nil
		}
		if at, ok := columns(rows[i], movementColumns); ok {
			return parseRows(portfolio.Movements, rows, i, at, movementLine), nil
		}
	}
	return portfolio.Export{}, portfolio.ErrUnknownFile
}

type lineParser func(cell func(column string) string) (portfolio.Movement, *portfolio.Skipped)

func parseRows(kind portfolio.FileKind, rows [][]string, header int, at map[string]int, parse lineParser) portfolio.Export {
	export := portfolio.Export{Kind: kind}
	for i := header + 1; i < len(rows); i++ {
		row := rows[i]
		if blank(row) {
			continue
		}
		cell := func(column string) string {
			if j := at[column]; j < len(row) {
				return row[j]
			}
			return ""
		}
		m, skipped := parse(cell)
		if skipped != nil {
			skipped.Row = i + 1
			export.Skipped = append(export.Skipped, *skipped)
			continue
		}
		export.Lines = append(export.Lines, portfolio.Line{Row: i + 1, Movement: m})
	}
	return export
}

func tradeLine(cell func(string) string) (portfolio.Movement, *portfolio.Skipped) {
	market := normal(cell("mercado"))
	if market != "mercado a vista" && market != "mercado fracionario" {
		return portfolio.Movement{}, &portfolio.Skipped{Reason: portfolio.NotAShare}
	}
	m := portfolio.Movement{Ticker: tickerOf(cell("codigo de negociacao"))}
	switch normal(cell("tipo de movimentacao")) {
	case "compra":
		m.Kind = portfolio.Buy
	case "venda":
		m.Kind = portfolio.Sell
	default:
		return portfolio.Movement{}, unreadable()
	}
	date, okDate := dateOf(cell("data do negocio"))
	quantity, okQuantity := quantityOf(cell("quantidade"))
	price, okPrice := priceOf(cell("preco"))
	if !okDate || !okQuantity || !okPrice || quantity == 0 || !shareTicker.MatchString(m.Ticker) {
		return portfolio.Movement{}, unreadable()
	}
	m.Date, m.Quantity, m.Price = date, quantity, price
	return m, nil
}

func movementLine(cell func(string) string) (portfolio.Movement, *portfolio.Skipped) {
	credit := normal(cell("entrada/saida")) == "credito"
	name := cell("movimentacao")
	var kind portfolio.Kind
	switch normal(name) {
	case "dividendo":
		kind = portfolio.Dividend
	case "juros sobre capital proprio":
		kind = portfolio.InterestOnEquity
	case "rendimento":
		kind = portfolio.Income
	case "desdobro":
		kind = portfolio.Split
	case "grupamento":
		kind = portfolio.ReverseSplit
	case "bonificacao em ativos":
		kind = portfolio.Bonus
	case "transferencia - liquidacao", "transferencia":
		return portfolio.Movement{}, &portfolio.Skipped{Reason: portfolio.Settlement}
	}
	// A reverse split takes shares out; the other events bring them or money in.
	if kind == "" || credit == (kind == portfolio.ReverseSplit) {
		return portfolio.Movement{}, &portfolio.Skipped{Reason: portfolio.Unhandled, Detail: clip(name, 60)}
	}
	product, _, _ := strings.Cut(cell("produto"), " - ")
	m := portfolio.Movement{Ticker: tickerOf(product), Kind: kind}
	date, ok := dateOf(cell("data"))
	if !ok || !shareTicker.MatchString(m.Ticker) {
		return portfolio.Movement{}, unreadable()
	}
	m.Date = date
	switch kind {
	case portfolio.Dividend, portfolio.InterestOnEquity, portfolio.Income:
		value, ok := moneyOf(cell("valor da operacao"))
		if !ok || value <= 0 {
			return portfolio.Movement{}, unreadable()
		}
		m.Value = value
	default:
		quantity, ok := quantityOf(cell("quantidade"))
		if !ok || quantity == 0 {
			return portfolio.Movement{}, unreadable()
		}
		m.Quantity = quantity
		if kind == portfolio.Bonus {
			// The company states the cost of a bonus share; without it, nothing.
			m.Price, _ = priceOf(cell("preco unitario"))
		}
	}
	return m, nil
}

func unreadable() *portfolio.Skipped { return &portfolio.Skipped{Reason: portfolio.Unreadable} }

func columns(row []string, wanted []string) (map[string]int, bool) {
	at := map[string]int{}
	for i, cell := range row {
		at[normal(cell)] = i
	}
	for _, w := range wanted {
		if _, ok := at[w]; !ok {
			return nil, false
		}
	}
	return at, true
}

// normal lowercases a text and takes its accents away.
func normal(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, strings.ToLower(strings.TrimSpace(s)))
	if err != nil {
		return strings.ToLower(strings.TrimSpace(s))
	}
	return strings.Join(strings.Fields(out), " ")
}

func tickerOf(s string) string {
	ticker := strings.ToUpper(strings.TrimSpace(s))
	if m := fractional.FindStringSubmatch(ticker); m != nil {
		return m[1]
	}
	return ticker
}

func blank(row []string) bool {
	for _, c := range row {
		if c != "" {
			return false
		}
	}
	return true
}

// excelEpoch is day zero of the serial dates of spreadsheets.
var excelEpoch = calendar.Date(1899, 12, 30)

// dateOf reads dd/mm/yyyy, or the serial number of a date cell.
func dateOf(s string) (time.Time, bool) {
	if d, err := time.Parse("02/01/2006", s); err == nil {
		return calendar.Date(d.Year(), d.Month(), d.Day()), d.Year() >= 1990 && d.Year() <= 2100
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 32874 || n > 73051 { // 1990 to 2100
		return time.Time{}, false
	}
	return excelEpoch.AddDate(0, 0, n), true
}

// number reads 1234.5, 1.234,50 and R$ 1.234,50.
func number(s string) (float64, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "R$"))
	if s == "" || s == "-" {
		return 0, false
	}
	if strings.Contains(s, ",") {
		s = strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && !math.IsInf(f, 0) && !math.IsNaN(f)
}

func quantityOf(s string) (int64, bool) {
	f, ok := number(s)
	if !ok || f < 0 || f > 1e10 || f != math.Trunc(f) {
		return 0, false
	}
	return int64(f), true
}

func priceOf(s string) (portfolio.Price, bool) {
	f, ok := number(s)
	if !ok {
		return 0, false
	}
	return portfolio.PriceOf(f)
}

func moneyOf(s string) (portfolio.Money, bool) {
	f, ok := number(s)
	if !ok {
		return 0, false
	}
	return portfolio.MoneyOf(f)
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// Reader reads exports with the errors of the portfolio package.
type Reader struct{}

// Read implements the reader of the use case.
func (Reader) Read(content []byte) (portfolio.Export, error) {
	export, err := Parse(content)
	switch {
	case errors.Is(err, ErrTooBig):
		return portfolio.Export{}, fmt.Errorf("%w: %w", portfolio.ErrFileTooBig, err)
	case errors.Is(err, ErrNotAWorkbook):
		return portfolio.Export{}, fmt.Errorf("%w: %w", portfolio.ErrUnknownFile, err)
	}
	return export, err
}
