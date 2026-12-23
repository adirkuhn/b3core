package b3_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/infrastructure/b3"
)

// row is a synthetic record. Prices are in centavos.
type row struct {
	bdi, ticker, market, name, class string
	close, bid, ask, strike, points  int // points have 6 decimals
	expiry, isin                     string
	factor                           int
	// unpriced has an average but no open, high, low or close, as BGIP4 on
	// 2021-05-18.
	unpriced bool
}

func (r row) String() string {
	if r.factor == 0 {
		r.factor = 1
	}
	if r.expiry == "" {
		r.expiry = "99991231"
	}
	open, high, low, average, last := r.close-10, r.close+20, r.close-20, r.close-5, r.close
	if r.unpriced {
		open, high, low, last = 0, 0, 0, 0
	}
	return fmt.Sprintf("0120261218%-2s%-12s%-3s%-12s%-10s   R$  %013d%013d%013d%013d%013d%013d%013d%05d%018d%018d%013d0%-8s%07d%013d%-12s100",
		r.bdi, r.ticker, r.market, r.name, r.class, open, high, low, average, last, r.bid, r.ask,
		7, 1500, 123456, r.strike, r.expiry, r.factor, r.points, r.isin)
}

func file(rows ...row) []byte {
	lines := []string{fmt.Sprintf("%-245s", "00COTAHIST.2026BOVESPA 20261218")}
	for _, r := range rows {
		lines = append(lines, r.String())
	}
	lines = append(lines, fmt.Sprintf("%-245s", fmt.Sprintf("99COTAHIST.2026BOVESPA 20261218%011d", len(rows))))
	return []byte(strings.Join(lines, "\r\n") + "\r\n")
}

var sample = []row{
	{bdi: "02", ticker: "ABCD4", market: "010", name: "ABC", class: "PN      N2", close: 4069, isin: "BRABCDACNPR6"},
	{bdi: "02", ticker: "AC\xc7O3", market: "010", name: "A\xc7O", class: "ON", close: 1000, isin: "BRACCOACNOR1"},
	{bdi: "14", ticker: "FUND11", market: "010", name: "FUND", class: "CI", close: 9000, isin: "BRFUNDCTF001", factor: 100},
	{bdi: "34", ticker: "BDRX34", market: "010", name: "BDR", class: "DRN", close: 5000, isin: "BRBDRXBDR001"},
	{bdi: "02", ticker: "IBOV11", market: "010", name: "IBOVESPA", class: "IBO", close: 16491300, isin: "BRIBOVINDM18", factor: 100},
	{bdi: "96", ticker: "ABCD4F", market: "020", name: "ABC", class: "PN", close: 4070, isin: "BRABCDACNPR6"},
	{bdi: "10", ticker: "ABCD1", market: "010", name: "ABC", class: "DIR", close: 10, isin: "BRABCDD01OR0"},
	{bdi: "78", ticker: "ABCDA400", market: "070", name: "ABCDE  FM", class: "PN      N2", close: 150, bid: 140, strike: 4000, expiry: "20270115", isin: "BRABCDACNPR6"},
	{bdi: "82", ticker: "ABCDM400", market: "080", name: "ABCD", class: "PN      N2", close: 120, strike: 4000, expiry: "20270115", isin: "BRABCDACNPR6"},
	{bdi: "74", ticker: "IBOVA170", market: "070", name: "IBOVE", class: "IBO/", close: 88500, points: 170000_000000, expiry: "20270113", isin: "BRIBOVINDM18", factor: 100},
}

// TestParseLeavesOutAFewInvalidTickers: B3 once wrote an option as
// "AZZAM50,5". One such record must not cost the whole day.
func TestParseLeavesOutAFewInvalidTickers(t *testing.T) {
	odd := row{bdi: "82", ticker: "AZZAM50,5", market: "080", name: "AZZA", class: "ON", close: 120, strike: 5050, expiry: "20270115", isin: "BRAZZAACNOR9"}
	rows := []row{sample[0]}
	for range 25 {
		rows = append(rows, sample[7])
	}
	day, err := b3.Parse(bytes.NewReader(file(append(rows, odd)...)))
	if err != nil || len(day.Assets) != 1 || len(day.Options) != 25 {
		t.Fatalf("day = %d assets, %d options, %v", len(day.Assets), len(day.Options), err)
	}
	// Many of them mean another layout or a damaged file.
	for range 11 {
		rows = append(rows, odd)
	}
	for range 300 {
		rows = append(rows, sample[7])
	}
	if _, err := b3.Parse(bytes.NewReader(file(rows...))); err == nil {
		t.Error("eleven invalid tickers accepted")
	}
	if _, err := b3.Parse(bytes.NewReader(file(sample[0], odd))); err == nil {
		t.Error("half the records with an invalid ticker accepted")
	}
}

// A share without a close cannot be stored, and one is no reason to refuse
// the day.
func TestParseLeavesOutAShareWithoutAClose(t *testing.T) {
	unpriced := row{bdi: "02", ticker: "BGIP4", market: "010", name: "BANESE", class: "PN", close: 2224, isin: "BRBGIPACNPR2", unpriced: true}
	day, err := b3.Parse(bytes.NewReader(file(sample[0], unpriced)))
	if err != nil || len(day.Assets) != 1 || day.Assets[0].Ticker != "ABCD4" {
		t.Fatalf("day = %+v, %v", day.Assets, err)
	}
}

func TestParse(t *testing.T) {
	rows := append([]row(nil), sample...)
	rows = append(rows[:1], rows[2:]...) // without the invalid ticker
	day, err := b3.Parse(bytes.NewReader(file(rows...)))
	if err != nil {
		t.Fatal(err)
	}
	if !day.Date.Equal(calendar.Date(2026, 12, 18)) || len(day.Assets) != 4 || len(day.Options) != 3 {
		t.Fatalf("day = %+v", day)
	}
	a := day.Assets[0]
	if a.Ticker != "ABCD4" || a.Class != "PN N2" || a.Kind != market.Stock || a.ISIN != "BRABCDACNPR6" || a.Open != 40.59 || a.High != 40.89 ||
		a.Low != 40.49 || a.Average != 40.64 || a.Close != 40.69 || a.Trades != 7 || a.Quantity != 1500 || a.Volume != 1234.56 || a.Distribution != 100 || !a.Date.Equal(day.Date) {
		t.Errorf("asset = %+v", a)
	}
	if f := day.Assets[1]; f.Kind != market.Fund || f.Close != 0.9 {
		t.Errorf("a price per 100 units = %+v", f)
	}
	if day.Assets[2].Kind != market.BDR || day.Assets[3].Kind != market.Index || day.Assets[3].Close != 164913 {
		t.Errorf("assets = %+v", day.Assets[2:])
	}
	c, p, i := day.Options[0], day.Options[1], day.Options[2]
	if c.Ticker != "ABCDA400" || c.Kind != pricing.Call || c.Style != market.European || c.Strike != 40 || c.Close != 1.5 ||
		c.Bid == nil || *c.Bid != 1.4 || c.Ask != nil || !c.Expiry.Equal(calendar.Date(2027, 1, 15)) || c.UnderlyingISIN != "BRABCDACNPR6" {
		t.Errorf("call = %+v", c)
	}
	if p.Kind != pricing.Put || p.Style != market.American {
		t.Errorf("put = %+v", p)
	}
	if i.Strike != 170000 || i.Close != 885 {
		t.Errorf("index option = %+v", i)
	}
}

// One file of B3 can contain both encodings.
func TestParseReadsBothEncodings(t *testing.T) {
	latin1, utf8 := sample[0], sample[0]
	latin1.name, utf8.name = "FROTA\xc2", "FROTA\u00c2"
	utf8.ticker = "ABCD3"
	day, err := b3.Parse(bytes.NewReader(file(latin1, utf8)))
	if err != nil {
		t.Fatal(err)
	}
	if day.Assets[0].Name != "FROTA\u00c2" || day.Assets[1].Name != "FROTA\u00c2" {
		t.Errorf("names = %q, %q", day.Assets[0].Name, day.Assets[1].Name)
	}
}

// Some options are quoted per 1,000 or 1,000,000 shares. Below the smallest
// stored price one share is worth nothing, and the rest of the day still counts.
func TestParseLeavesOutOptionsWithoutValue(t *testing.T) {
	worthless, smallest := sample[7], sample[7]
	worthless.ticker, worthless.close, worthless.factor = "ABCDA401", 9999, 1_000_000
	smallest.ticker, smallest.close, smallest.factor = "ABCDA402", 100, 10_000
	day, err := b3.Parse(bytes.NewReader(file(sample[0], worthless, sample[7], smallest)))
	if err != nil {
		t.Fatal(err)
	}
	if len(day.Assets) != 1 || len(day.Options) != 2 || day.Options[0].Ticker != "ABCDA400" || day.Options[1].Ticker != "ABCDA402" {
		t.Errorf("day = %+v", day)
	}
}

// A file can list an asset twice, the second time with its ex-rights mark.
func TestParseKeepsTheLastRowOfAnAsset(t *testing.T) {
	marked := sample[2]
	marked.class = "CI  ER"
	day, err := b3.Parse(bytes.NewReader(file(sample[2], sample[0], marked)))
	if err != nil {
		t.Fatal(err)
	}
	if len(day.Assets) != 2 || day.Assets[0].Ticker != "FUND11" || day.Assets[0].Class != "CI ER" || day.Assets[1].Ticker != "ABCD4" {
		t.Errorf("assets = %+v", day.Assets)
	}
}

// Files until 18 December 2025, and some of early 2026, count the header and
// the trailer too, and their header can name the day after the session.
func TestParseReadsTheOlderStyle(t *testing.T) {
	older := bytes.Replace(file(sample[0], sample[7]), []byte("00000000002"), []byte("00000000004"), 1)
	older = bytes.ReplaceAll(older, []byte("BOVESPA 20261218"), []byte("BOVESPA 20261219"))
	day, err := b3.Parse(bytes.NewReader(older))
	if err != nil || !day.Date.Equal(calendar.Date(2026, 12, 18)) || len(day.Assets) != 1 || len(day.Options) != 1 {
		t.Errorf("Parse() = %+v, %v", day, err)
	}
}

func TestParseRejectsDamagedFiles(t *testing.T) {
	good := file(sample[0], sample[7])
	for name, data := range map[string][]byte{
		"empty":          nil,
		"no header":      good[247:],
		"truncated":      good[:500],
		"no trailer":     good[:247*3],
		"wrong count":    bytes.Replace(good, []byte("00000000002"), []byte("00000000003"), 1),
		"record cut":     append(append([]byte(nil), good[:247*2]...), good[247*3:]...),
		"no records":     file(),
		"mixed days":     bytes.Replace(file(sample[0], sample[5]), []byte("012026121896"), []byte("012026121796"), 1),
		"bad day":        bytes.ReplaceAll(good, []byte("0120261218"), []byte("0120261318")),
		"other length":   bytes.Replace(good, []byte("PN      N2"), []byte("PN     N2"), 1),
		"letters":        bytes.Replace(good, []byte("0000000004069"), []byte("00000000040X9"), 1),
		"invalid ticker": file(sample[1]),
		"other day":      bytes.Replace(good, []byte("0120261218"), []byte("0120261217"), 1),
		"bad expiry":     bytes.Replace(good, []byte("20270115"), []byte("20271315"), 1),
		"no strike":      file(sample[0], row{bdi: "78", ticker: "ABCDA400", market: "070", name: "ABCD", class: "PN", close: 150, expiry: "20270115", isin: "BRABCDACNPR6"}),
		"other file":     []byte("<html>maintenance</html>"),
	} {
		if day, err := b3.Parse(bytes.NewReader(data)); err == nil {
			t.Errorf("%s: accepted as %+v", name, day)
		}
	}
}

func zipped(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	w := zip.NewWriter(&buffer)
	for name, data := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func serve(t *testing.T, answers map[string][]byte) b3.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer, ok := answers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(answer)
	}))
	t.Cleanup(server.Close)
	return b3.NewClient(b3.Hosts{Files: server.URL, Quotes: server.URL})
}

func TestDaily(t *testing.T) {
	const path = "/InstDados/SerHist/COTAHIST_D18122026.ZIP"
	friday := calendar.Date(2026, 12, 18)
	day, err := serve(t, map[string][]byte{path: zipped(t, map[string][]byte{"COTAHIST_D18122026.TXT": file(sample[0])})}).Daily(t.Context(), friday)
	if err != nil || len(day.Assets) != 1 {
		t.Errorf("Daily() = %+v, %v", day, err)
	}
	if _, err := serve(t, nil).Daily(t.Context(), friday); !errors.Is(err, market.ErrNotPublished) {
		t.Errorf("missing file: %v", err)
	}
	other := bytes.ReplaceAll(file(sample[0]), []byte("20261218"), []byte("20261217"))
	for name, answer := range map[string][]byte{
		"not a zip":   []byte("<html>"),
		"two files":   zipped(t, map[string][]byte{"a": file(), "b": file()}),
		"another day": zipped(t, map[string][]byte{"a": other}),
	} {
		if _, err := serve(t, map[string][]byte{path: answer}).Daily(t.Context(), friday); err == nil || errors.Is(err, market.ErrNotPublished) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestQuote(t *testing.T) {
	const path = "/mds/api/v1/instrumentQuotation/ABCD4"
	answer := func(s string) map[string][]byte { return map[string][]byte{path: []byte(s)} }
	good := `{"BizSts":{"cd":"OK"},"Msg":{"dtTm":"2026-12-18 11:11:38"},"Trad":[{"scty":{"SctyQtn":{"opngPric":39.99,"minPric":39.91,"maxPric":40.8,"avrgPric":40.5,"curPrc":40.75,"prcFlcn":1.5},"symb":"ABCD4"},"ttlQty":3}]}`
	got, err := serve(t, answer(good)).Quote(t.Context(), "ABCD4")
	want := market.DelayedQuote{Ticker: "ABCD4", Price: 40.75, Open: 39.99, High: 40.8, Low: 39.91, Change: 0.015, FetchedAt: got.FetchedAt}
	if err != nil || got != want || time.Since(got.FetchedAt) > time.Minute {
		t.Errorf("Quote() = %+v, %v", got, err)
	}
	for name, body := range map[string]string{
		"unknown":     `{"BizSts":{"cd":"NOK","desc":"Quotation not available."}}`,
		"no trades":   `{"BizSts":{"cd":"OK"},"Trad":[]}`,
		"no price":    `{"BizSts":{"cd":"OK"},"Trad":[{"scty":{"SctyQtn":{},"symb":"ABCD4"}}]}`,
		"other asset": strings.Replace(good, `"symb":"ABCD4"`, `"symb":"ABCD3"`, 1),
	} {
		if _, err := serve(t, answer(body)).Quote(t.Context(), "ABCD4"); !errors.Is(err, market.ErrNotPublished) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := serve(t, nil).Quote(t.Context(), "../../x"); err == nil || errors.Is(err, market.ErrNotPublished) {
		t.Errorf("invalid ticker: %v", err)
	}
}

func TestToday(t *testing.T) {
	const path = "/mds/api/v1/DailyFluctuationHistory/ABCD4"
	answer := func(s string) map[string][]byte { return map[string][]byte{path: []byte(s)} }
	good := `{"BizSts":{"cd":"OK"},"Msg":{"dtTm":"2026-12-21 13:56:20"},"TradgFlr":{"TradgFlrSts":{},"date":"2026-12-21","scty":{"lstQtn":[` +
		`{"closPric":41.06,"dtTm":"10:04:00","prcFlcn":0.9},{"closPric":41.04,"dtTm":"10:03:00","prcFlcn":0.86}],"symb":"ABCD4"}}}`
	got, err := serve(t, answer(good)).Today(t.Context(), "ABCD4")
	day := calendar.Date(2026, 12, 21)
	if err != nil || len(got) != 2 || !got[0].At.Equal(calendar.At(day, 603)) || got[0].Price != 41.04 || !got[1].At.Equal(calendar.At(day, 604)) || got[1].Price != 41.06 {
		t.Errorf("Today() = %+v, %v", got, err)
	}
	for name, body := range map[string]string{
		"unknown":     `{"BizSts":{"cd":"NOK","desc":"Quotation not available."}}`,
		"no prices":   `{"BizSts":{"cd":"OK"},"TradgFlr":{"date":"2026-12-21","scty":{"lstQtn":[],"symb":"ABCD4"}}}`,
		"other asset": strings.Replace(good, `"symb":"ABCD4"`, `"symb":"ABCD3"`, 1),
	} {
		if _, err := serve(t, answer(body)).Today(t.Context(), "ABCD4"); !errors.Is(err, market.ErrNotPublished) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, body := range map[string]string{
		"not JSON":   "<html>",
		"bad day":    strings.Replace(good, `"date":"2026-12-21"`, `"date":"21/12"`, 1),
		"bad time":   strings.Replace(good, "10:03:00", "25:03:00", 1),
		"no price":   strings.Replace(good, "41.04", "0", 1),
		"huge price": strings.Replace(good, "41.04", "1e12", 1),
	} {
		if got, err := serve(t, answer(body)).Today(t.Context(), "ABCD4"); err == nil || errors.Is(err, market.ErrNotPublished) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	if _, err := serve(t, nil).Today(t.Context(), "../../x"); err == nil || errors.Is(err, market.ErrNotPublished) {
		t.Errorf("invalid ticker: %v", err)
	}
}
