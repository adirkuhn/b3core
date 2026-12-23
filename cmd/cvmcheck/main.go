// Command cvmcheck reads archives of the CVM as the fundamentals job does and
// prints what it found for one company, to check the account mapping against
// the published statements. It writes nothing to the database.
//
//	go run ./cmd/cvmcheck -cnpj 00.000.000/0001-00 -dfp 2025,2026 -itr 2026 -fca 2026
//
// With -all instead of -cnpj it audits every listed company: one JSON line
// for each company with a flag, then a summary. Add -unlisted to audit the
// companies without shares on the exchange too.
//
// With -dir, archives are read from that folder (named as on the site, such as
// dfp_cia_aberta_2025.zip) instead of being downloaded.
package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/infrastructure/cvm"
)

func main() {
	cnpj := flag.String("cnpj", "", "CNPJ of the company, as 00.000.000/0001-00")
	dfp := flag.String("dfp", "", "years of the DFP to read, such as 2025,2026")
	itr := flag.String("itr", "", "years of the ITR to read, such as 2025,2026")
	fca := flag.Int("fca", 0, "year of the FCA to read, 0 for none")
	dir := flag.String("dir", "", "folder with the archives, instead of downloading them")
	all := flag.Bool("all", false, "audit every company instead of reporting one")
	unlisted := flag.Bool("unlisted", false, "with -all, audit companies without shares on the exchange too")
	flag.Parse()
	if *cnpj == "" && !*all {
		flag.Usage()
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	src := source{dir: *dir, client: cvm.NewClient(cvm.Host)}
	var statements fundamentals.Statements
	var companies []fundamentals.Company
	archives, err := archivesOf(appfundamentals.Yearly, *dfp)
	if err == nil {
		var quarterly []appfundamentals.Archive
		quarterly, err = archivesOf(appfundamentals.Quarterly, *itr)
		archives = append(archives, quarterly...)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, a := range archives {
		s, err := src.statements(ctx, a)
		if err != nil {
			fail(a, err)
		}
		statements.Flows = append(statements.Flows, s.Flows...)
		statements.Balances = append(statements.Balances, s.Balances...)
		statements.Capital = append(statements.Capital, s.Capital...)
	}
	if *fca != 0 {
		a := appfundamentals.Archive{Document: appfundamentals.Register, Year: *fca}
		if companies, err = src.register(ctx, a); err != nil {
			fail(a, err)
		}
	}
	if *all {
		err = audit(os.Stdout, statements, companies, !*unlisted)
	} else {
		err = report(os.Stdout, *cnpj, statements, companies)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// archivesOf reads a list of years such as 2025,2026.
func archivesOf(doc appfundamentals.Document, years string) ([]appfundamentals.Archive, error) {
	var out []appfundamentals.Archive
	for _, text := range strings.Split(years, ",") {
		if text = strings.TrimSpace(text); text == "" {
			continue
		}
		year, err := strconv.Atoi(text)
		if err != nil || year < 2010 || year > 2100 {
			return nil, fmt.Errorf("%s: %q is no year", doc, text)
		}
		out = append(out, appfundamentals.Archive{Document: doc, Year: year})
	}
	return out, nil
}

func fail(a appfundamentals.Archive, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", a.Name(), err)
	os.Exit(1)
}

type source struct {
	dir    string
	client cvm.Client
}

func (s source) open(a appfundamentals.Archive, read func(*zip.Reader) error) error {
	r, err := zip.OpenReader(filepath.Join(s.dir, a.Name()+".zip"))
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	return read(&r.Reader)
}

func (s source) statements(ctx context.Context, a appfundamentals.Archive) (out fundamentals.Statements, err error) {
	if s.dir == "" {
		return s.client.Statements(ctx, a)
	}
	err = s.open(a, func(r *zip.Reader) (err error) { out, err = cvm.ReadStatements(r); return err })
	return out, err
}

func (s source) register(ctx context.Context, a appfundamentals.Archive) (out []fundamentals.Company, err error) {
	if s.dir == "" {
		return s.client.Register(ctx, a)
	}
	err = s.open(a, func(r *zip.Reader) (err error) { out, err = cvm.ReadRegister(r); return err })
	return out, err
}

type filed struct {
	FiledFor string `json:"filed_for"`
	Version  int    `json:"version"`
	Value    any    `json:"value"`
}

type summary struct {
	Company           *fundamentals.Company   `json:"company,omitempty"`
	Basis             fundamentals.Basis      `json:"basis"`
	Flows             []filed                 `json:"flows"`
	Balances          []filed                 `json:"balances"`
	Capital           []filed                 `json:"capital"`
	Trailing          *fundamentals.Flow      `json:"trailing,omitempty"`
	Shares            fundamentals.ShareCount `json:"shares"`
	SharesInThousands bool                    `json:"shares_in_thousands"`
	Financial         bool                    `json:"financial"`
	CompaniesInFCA    int                     `json:"companies_in_fca"`
}

// report prints, as JSON, every value read for the company, the trailing
// twelve months and the shares outstanding that the screener would use.
func report(w io.Writer, cnpj string, s fundamentals.Statements, companies []fundamentals.Company) error {
	out := summary{Flows: []filed{}, Balances: []filed{}, Capital: []filed{}, CompaniesInFCA: len(companies)}
	for i := range companies {
		if companies[i].CNPJ == cnpj {
			out.Company = &companies[i]
			out.Financial = companies[i].Financial()
		}
	}
	var flows []fundamentals.Flow
	var balances []fundamentals.Balance
	var capital []fundamentals.Capital
	for _, f := range s.Flows {
		if f.Value.CNPJ == cnpj {
			flows = append(flows, f.Value)
		}
	}
	for _, b := range s.Balances {
		if b.Value.CNPJ == cnpj {
			balances = append(balances, b.Value)
		}
	}
	flows, _, out.Basis = fundamentals.OneBasis(flows, balances)
	for _, f := range s.Flows {
		if f.Value.CNPJ == cnpj && f.Value.Basis == out.Basis {
			out.Flows = append(out.Flows, filed{f.FiledFor.Format(time.DateOnly), f.Version, f.Value})
		}
	}
	for _, b := range s.Balances {
		if b.Value.CNPJ == cnpj && b.Value.Basis == out.Basis {
			out.Balances = append(out.Balances, filed{b.FiledFor.Format(time.DateOnly), b.Version, b.Value})
		}
	}
	var last fundamentals.Capital
	for _, c := range s.Capital {
		if c.Value.CNPJ == cnpj {
			out.Capital = append(out.Capital, filed{c.FiledFor.Format(time.DateOnly), c.Version, c.Value})
			capital = append(capital, c.Value)
			if c.Value.End.After(last.End) {
				last = c.Value
			}
		}
	}
	if len(out.Flows)+len(out.Balances)+len(out.Capital) == 0 && out.Company == nil {
		return errors.New("nothing read for this CNPJ")
	}
	if ttm, ok := fundamentals.Trailing(flows); ok {
		out.Trailing = &ttm
	}
	out.Shares = fundamentals.SharesFrom(flows, capital)
	out.SharesInThousands = out.Shares.Ordinary+out.Shares.Preferred > last.Ordinary-last.TreasuryOrdinary+last.Preferred-last.TreasuryPreferred
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(out)
}
