package b3_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/infrastructure/b3"
	"github.com/adirkuhn/b3core/internal/fetch"
)

type entry struct {
	name     string
	modified time.Time
	data     []byte
	// filler adds this many empty lines without holding them in memory.
	filler int64
}

type newlines struct{}

func (newlines) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = '\n'
	}
	return len(p), nil
}

func zipOf(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		f, err := w.CreateHeader(&zip.FileHeader{Name: e.name, Modified: e.modified, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(e.data); err != nil {
			t.Fatal(err)
		}
		if _, err := io.CopyN(f, newlines{}, e.filler); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// nested wraps versions as B3 does: a ZIP with one archive inside.
func nested(t *testing.T, inner string, versions ...entry) []byte {
	return zipOf(t, entry{name: inner, data: zipOf(t, versions...)})
}

// serve answers every file name with its archive, and records the requests.
func serveSessions(t *testing.T, files map[string][]byte) (b3.Client, *[]string) {
	t.Helper()
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("filelist")
		asked = append(asked, r.URL.Path+"?"+name)
		if data, ok := files[name]; ok {
			_, _ = w.Write(data)
			return
		}
		_, _ = w.Write(zipOf(t)) // B3 answers a missing file with an empty archive
	}))
	t.Cleanup(server.Close)
	return b3.NewClient(b3.Hosts{Sessions: server.URL}), &asked
}

var session = calendar.Date(2026, 12, 18)

const peFile = "20261218\r\n" +
	"ABCDA400;C;A;20270115;40.0;1.52;30.7363511622\r\n" +
	"ABCDM400;V;E;20270115;40.0;0.9;28.5\r\n"

func TestPremiumFile(t *testing.T) {
	client, asked := serveSessions(t, map[string][]byte{
		"PE261218.ex_": nested(t, "PE261218.ex_", entry{name: "PE261218.txt", data: []byte(peFile)}),
	})
	got, versions, err := client.OptionReferences(t.Context(), market.PremiumFile, session)
	if err != nil || versions != 1 || len(got) != 2 {
		t.Fatalf("OptionReferences() = %+v, %d, %v", got, versions, err)
	}
	call, put := got[0], got[1]
	if call.Ticker != "ABCDA400" || !call.Expiry.Equal(calendar.Date(2027, 1, 15)) || call.Kind != pricing.Call ||
		call.Style != market.American || call.Strike != 40 || *call.ReferencePremium != 1.52 ||
		*call.ReferenceVolatility != 0.307363511622 || call.OpenInterest != nil {
		t.Errorf("call = %+v", call)
	}
	if put.Kind != pricing.Put || put.Style != market.European || *put.ReferenceVolatility != 0.285 {
		t.Errorf("put = %+v", put)
	}
	if (*asked)[0] != "/pesquisapregao/download?PE261218.ex_" {
		t.Errorf("asked %v", *asked)
	}
}

func TestPremiumFileOfAnotherDayIsRejected(t *testing.T) {
	client, _ := serveSessions(t, map[string][]byte{
		"PE261218.ex_": nested(t, "PE261218.ex_", entry{name: "PE261218.txt", data: []byte(strings.Replace(peFile, "20261218", "20261217", 1))}),
	})
	if _, _, err := client.OptionReferences(t.Context(), market.PremiumFile, session); err == nil {
		t.Error("a file of another day was accepted")
	}
}

func TestDamagedPremiumLineNamesTheLine(t *testing.T) {
	client, _ := serveSessions(t, map[string][]byte{
		"PE261218.ex_": nested(t, "PE261218.ex_", entry{name: "PE261218.txt", data: []byte(peFile + "ABCDA410;C;A;20270115;x;1;2\r\n")}),
	})
	_, _, err := client.OptionReferences(t.Context(), market.PremiumFile, session)
	if err == nil || !strings.Contains(err.Error(), "line 4") {
		t.Errorf("error = %v, want one that names line 4", err)
	}
}

// TestPremiumFileLeavesOutAFewInvalidTickers, like the daily COTAHIST file.
func TestPremiumFileLeavesOutAFewInvalidTickers(t *testing.T) {
	odd := "AZZAM50,5;V;A;20270115;50.5;0.2;31\r\n"
	references := func(data string) ([]market.OptionReference, error) {
		client, _ := serveSessions(t, map[string][]byte{
			"PE261218.ex_": nested(t, "PE261218.ex_", entry{name: "PE261218.txt", data: []byte(data)}),
		})
		got, _, err := client.OptionReferences(t.Context(), market.PremiumFile, session)
		return got, err
	}
	if got, err := references(peFile + odd); err != nil || len(got) != 2 {
		t.Errorf("one odd ticker: %+v, %v", got, err)
	}
	if _, err := references(peFile + strings.Repeat(odd, 11)); err == nil {
		t.Error("eleven invalid tickers accepted")
	}
}

func TestEmptyArchiveIsNotPublished(t *testing.T) {
	client, _ := serveSessions(t, nil)
	for _, file := range []market.ReferenceFile{market.PremiumFile, market.PriceReport} {
		if _, _, err := client.OptionReferences(t.Context(), file, session); !errors.Is(err, market.ErrNotPublished) {
			t.Errorf("%s: error = %v, want ErrNotPublished", file, err)
		}
	}
}

// report is a price report with the given records.
func report(records ...string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:bvmf.052.01.xsd"><BizGrp><Document xmlns="urn:bvmf.217.01.xsd"><PricRptV03>` +
		strings.Join(records, "") + `</PricRptV03></Document></BizGrp></Document>`)
}

func priceRecord(ticker, attributes string) string {
	return fmt.Sprintf(`<PricRpt><TradDt><Dt>2026-12-18</Dt></TradDt><SctyId><TckrSymb>%s</TckrSymb></SctyId>
		<FinInstrmAttrbts>%s</FinInstrmAttrbts></PricRpt>`, ticker, attributes)
}

func TestPriceReportMergesVersions(t *testing.T) {
	evening, night := time.Date(2026, 12, 18, 22, 41, 0, 0, time.UTC), time.Date(2026, 12, 19, 0, 29, 0, 0, time.UTC)
	first := report(
		priceRecord("ABCDA400", `<OpnIntrst>100</OpnIntrst><BestBidPric Ccy="BRL">1.4</BestBidPric>`),
		priceRecord("ABCDM400", `<OpnIntrst>7</OpnIntrst>`),
		// Spreads of rates can have negative offers.
		priceRecord("DIIV27F28", `<BestBidPric Ccy="BRL">-0.065</BestBidPric>`),
		// A few futures carry the next session. They are left out.
		strings.Replace(priceRecord("BGIF27", `<OpnIntrst>5</OpnIntrst>`), "2026-12-18", "2026-12-21", 1),
	)
	// The newer version lacks ABCDM400 and changes the open interest of ABCDA400.
	last := report(priceRecord("ABCDA400", `<OpnIntrst>120</OpnIntrst><BestAskPric Ccy="BRL">1.6</BestAskPric>`))
	// The archive lists the newer version first, as B3 sometimes does.
	client, _ := serveSessions(t, map[string][]byte{
		"PR261218.zip": nested(t, "PR261218.zip", entry{name: "b.xml", modified: night, data: last}, entry{name: "a.xml", modified: evening, data: first}),
	})
	got, versions, err := client.OptionReferences(t.Context(), market.PriceReport, session)
	if err != nil || versions != 2 || len(got) != 3 {
		t.Fatalf("OptionReferences() = %+v, %d, %v", got, versions, err)
	}
	byTicker := map[string]market.OptionReference{}
	for _, r := range got {
		byTicker[r.Ticker] = r
	}
	a, m := byTicker["ABCDA400"], byTicker["ABCDM400"]
	if *a.OpenInterest != 120 || *a.Bid != 1.4 || *a.Ask != 1.6 || a.ReferencePremium != nil {
		t.Errorf("ABCDA400 = %+v", a)
	}
	if m.OpenInterest == nil || *m.OpenInterest != 7 {
		t.Errorf("ABCDM400 = %+v, want it kept from the older version", m)
	}
}

func TestPriceReportOfAnotherDayIsRejected(t *testing.T) {
	client, _ := serveSessions(t, map[string][]byte{
		"PR261218.zip": nested(t, "PR261218.zip", entry{name: "a.xml", data: []byte(strings.Replace(string(report(
			priceRecord("ABCDA400", "<OpnIntrst>1</OpnIntrst>"))), "2026-12-18", "2026-12-17", 1))}),
	})
	if _, _, err := client.OptionReferences(t.Context(), market.PriceReport, session); err == nil {
		t.Error("a report of another day was accepted")
	}
}

// B3's archive of 2026-07-31 holds a stray report of 2020-12-15 next to the
// three of the session: it is left out, the others read.
func TestPriceReportLeavesOutAStrayVersion(t *testing.T) {
	stray := []byte(strings.Replace(string(report(priceRecord("ABCDA400", "<OpnIntrst>1</OpnIntrst>"))), "2026-12-18", "2020-12-15", 1))
	evening, night := time.Date(2026, 12, 18, 22, 41, 0, 0, time.UTC), time.Date(2026, 12, 19, 0, 29, 0, 0, time.UTC)
	client, _ := serveSessions(t, map[string][]byte{
		"PR261218.zip": nested(t, "PR261218.zip", entry{name: "old.xml", modified: time.Date(2020, 12, 15, 3, 28, 0, 0, time.UTC), data: stray},
			entry{name: "a.xml", modified: evening, data: report(priceRecord("ABCDA400", "<OpnIntrst>100</OpnIntrst>"))},
			entry{name: "b.xml", modified: night, data: report(priceRecord("ABCDA400", "<OpnIntrst>120</OpnIntrst>"))}),
	})
	got, versions, err := client.OptionReferences(t.Context(), market.PriceReport, session)
	if err != nil || versions != 2 || len(got) != 1 || *got[0].OpenInterest != 120 {
		t.Fatalf("OptionReferences() = %+v, %d, %v", got, versions, err)
	}
	// A version that cannot be read still fails.
	client, _ = serveSessions(t, map[string][]byte{
		"PR261218.zip": nested(t, "PR261218.zip", entry{name: "a.xml", modified: evening, data: report(priceRecord("ABCDA400", "<OpnIntrst>100</OpnIntrst>"))},
			entry{name: "b.xml", modified: night, data: []byte("<Document><PricRpt><TradDt>")}),
	})
	if _, _, err := client.OptionReferences(t.Context(), market.PriceReport, session); err == nil {
		t.Error("a damaged version was accepted")
	}
}

func TestOversizedVersionIsRejected(t *testing.T) {
	client, _ := serveSessions(t, map[string][]byte{
		"PE261218.ex_": nested(t, "PE261218.ex_", entry{name: "PE261218.txt", data: []byte(peFile), filler: 201 << 20}),
	})
	if _, _, err := client.OptionReferences(t.Context(), market.PremiumFile, session); !errors.Is(err, fetch.ErrTooLarge) {
		t.Errorf("error = %v, want ErrTooLarge", err)
	}
}

func TestArchiveWithTooManyVersionsIsRejected(t *testing.T) {
	versions := make([]entry, 21)
	for i := range versions {
		versions[i] = entry{name: fmt.Sprintf("v%d.txt", i), data: []byte(peFile)}
	}
	client, _ := serveSessions(t, map[string][]byte{"PE261218.ex_": nested(t, "PE261218.ex_", versions...)})
	if _, _, err := client.OptionReferences(t.Context(), market.PremiumFile, session); err == nil {
		t.Error("an archive with 21 versions was read")
	}
}
