package cvm

import (
	"archive/zip"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/adirkuhn/b3core/domain/fundamentals"
)

var shareTicker = regexp.MustCompile(`^[A-Z][A-Z0-9]{3}[0-9]{1,2}$`)

// ReadRegister reads the active companies of an FCA archive with the
// tickers of their shares on the exchange. Of each company the highest
// version is kept.
func ReadRegister(archive *zip.Reader) ([]fundamentals.Company, error) {
	type versioned struct {
		version int
		company fundamentals.Company
	}
	companies := map[string]versioned{}
	type listings struct {
		version int
		items   []fundamentals.Listing
	}
	tickers := map[string]*listings{}
	for _, f := range archive.File {
		var err error
		switch {
		case strings.Contains(f.Name, "_geral_"):
			err = readCSV(f, func(row func(string) string) {
				version, err := strconv.Atoi(row("Versao"))
				cnpj := row("CNPJ_Companhia")
				if err != nil || cnpj == "" {
					return
				}
				if old, ok := companies[cnpj]; ok && old.version >= version {
					return
				}
				companies[cnpj] = versioned{version, fundamentals.Company{CNPJ: cnpj, CVMCode: row("Codigo_CVM"), Name: row("Nome_Empresarial"),
					Sector: row("Setor_Atividade"), Activity: clip(row("Descricao_Atividade"), 500)}}
				if row("Situacao_Registro_CVM") != "Ativo" {
					companies[cnpj] = versioned{version, fundamentals.Company{}}
				}
			})
		case strings.Contains(f.Name, "_valor_mobiliario_"):
			err = readCSV(f, func(row func(string) string) {
				version, err := strconv.Atoi(row("Versao"))
				if err != nil {
					return
				}
				var class fundamentals.Class
				switch kind := row("Valor_Mobiliario"); {
				case kind == "Ações Ordinárias":
					class = fundamentals.Ordinary
				case strings.HasPrefix(kind, "Ações Preferenciais"):
					class = fundamentals.Preferred
				default:
					return
				}
				ticker := strings.ToUpper(row("Codigo_Negociacao"))
				if !shareTicker.MatchString(ticker) || row("Mercado") != "Bolsa" || row("Data_Fim_Negociacao") != "" {
					return
				}
				// The number of the ticker tells the class: companies file the same
				// ordinary share again as preferred, or an ordinary one as preferred.
				switch ticker[4:] {
				case "3":
					class = fundamentals.Ordinary
				case "4", "5", "6", "7", "8":
					class = fundamentals.Preferred
				}
				cnpj := row("CNPJ_Companhia")
				l := tickers[cnpj]
				switch {
				case l == nil || version > l.version:
					tickers[cnpj] = &listings{version, []fundamentals.Listing{{Ticker: ticker, Class: class}}}
				case version == l.version:
					l.items = append(l.items, fundamentals.Listing{Ticker: ticker, Class: class})
				}
			})
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	var out []fundamentals.Company
	for cnpj, v := range companies {
		l := tickers[cnpj]
		if v.company.CNPJ == "" || l == nil {
			continue
		}
		c := v.company
		c.Listings = l.items
		slices.SortFunc(c.Listings, func(a, b fundamentals.Listing) int {
			return strings.Compare(a.Ticker+string(a.Class), b.Ticker+string(b.Class))
		})
		// Each ticker once, as it is saved once.
		c.Listings = slices.CompactFunc(c.Listings, func(a, b fundamentals.Listing) bool { return a.Ticker == b.Ticker })
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b fundamentals.Company) int { return strings.Compare(a.CNPJ, b.CNPJ) })
	return out, nil
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
