package b3

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/internal/fetch"
)

// maxVersions limits the number of files in an archive.
const maxVersions = 20

// sessionFile names a file as B3 publishes it and limits each unpacked
// version. The code of a request never becomes part of an address: only
// these names do.
type sessionFile struct {
	pattern string
	limit   int64
}

var sessionFiles = map[market.ReferenceFile]sessionFile{
	market.PremiumFile: {"PE%s.ex_", 200 << 20}, // about 4 MB
	market.PriceReport: {"PR%s.zip", 300 << 20}, // about 140 MB
}

// OptionReferences returns what a file says about options in a session, and
// the number of versions read, or ErrNotPublished.
func (c Client) OptionReferences(ctx context.Context, file market.ReferenceFile, date time.Time) ([]market.OptionReference, int, error) {
	spec, ok := sessionFiles[file]
	if !ok {
		return nil, 0, fmt.Errorf("b3: unknown file %q", file)
	}
	archive, err := c.files.Get(ctx, c.hosts.Sessions+"/pesquisapregao/download?filelist="+fmt.Sprintf(spec.pattern, date.Format("060102")))
	if err != nil {
		return nil, 0, err
	}
	versions, err := openVersions(archive)
	if err != nil {
		return nil, 0, err
	}
	merged := map[string]*market.OptionReference{}
	var order []string
	read := 0
	var other error
	for i, v := range versions {
		err := readVersion(v, spec.limit, func(r io.Reader) error {
			if file == market.PremiumFile {
				return parsePremiums(r, date, merged, &order)
			}
			return parsePriceReport(r, date, merged, &order)
		})
		// B3 sometimes leaves a report of another day in the archive (one of
		// 2020-12-15 next to those of 2026-07-31). It is left out, unless all are.
		if errors.Is(err, errOtherSession) {
			other = fmt.Errorf("%s version %d: %w", file, i+1, err)
			continue
		}
		if err != nil {
			return nil, 0, fmt.Errorf("%s version %d: %w", file, i+1, err)
		}
		read++
	}
	if read == 0 && other != nil {
		return nil, 0, other
	}
	references := make([]market.OptionReference, len(order))
	for i, ticker := range order {
		references[i] = *merged[ticker]
	}
	return references, read, nil
}

// openVersions opens the archive inside the archive and returns its files,
// oldest first. B3 answers a file that does not exist yet with an empty
// archive. File names are never used as paths.
func openVersions(archive []byte) ([]*zip.File, error) {
	outer, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	if len(outer.File) == 0 {
		return nil, market.ErrNotPublished
	}
	if len(outer.File) != 1 {
		return nil, fmt.Errorf("archive has %d files, want 1", len(outer.File))
	}
	// The inner archive is compressed already, so it is about as large as the download.
	var inner []byte
	if err := readVersion(outer.File[0], maxDownload, func(r io.Reader) (err error) {
		inner, err = fetch.ReadAll(r, maxDownload)
		return err
	}); err != nil {
		return nil, err
	}
	// A .ex_ file is a program that unpacks itself. It is only read as a ZIP.
	versions, err := zip.NewReader(bytes.NewReader(inner), int64(len(inner)))
	if err != nil {
		return nil, fmt.Errorf("open inner archive: %w", err)
	}
	if len(versions.File) == 0 {
		return nil, market.ErrNotPublished
	}
	// B3 publishes up to four versions a session.
	if len(versions.File) > maxVersions {
		return nil, fmt.Errorf("inner archive has %d files, want at most %d", len(versions.File), maxVersions)
	}
	files := slices.Clone(versions.File)
	slices.SortStableFunc(files, func(a, b *zip.File) int { return a.Modified.Compare(b.Modified) })
	return files, nil
}

// readVersion reads one file of an archive and fails once it passes the
// limit, whatever size the archive claims.
func readVersion(f *zip.File, limit int64, read func(io.Reader) error) (err error) {
	rc, err := f.Open()
	if err != nil {
		return fmt.Errorf("open version: %w", err)
	}
	defer func() { err = errors.Join(err, rc.Close()) }()
	limited := &io.LimitedReader{R: rc, N: limit + 1}
	if err := read(limited); err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, limited); err != nil {
		return err
	}
	if limited.N <= 0 {
		return fetch.ErrTooLarge
	}
	return nil
}

// reference returns the entry of a ticker, created in the order of reading.
func reference(merged map[string]*market.OptionReference, order *[]string, ticker string) *market.OptionReference {
	r, ok := merged[ticker]
	if !ok {
		r = &market.OptionReference{Ticker: ticker}
		merged[ticker] = r
		*order = append(*order, ticker)
	}
	return r
}

// parsePremiums reads PE: a line with the date, then
// ticker;C or V;A or E;expiry;strike;premium;volatility in percent.
func parsePremiums(r io.Reader, date time.Time, merged map[string]*market.OptionReference, order *[]string) error {
	lines := bufio.NewScanner(r)
	lines.Buffer(make([]byte, 4096), 4096)
	if !lines.Scan() {
		return errors.Join(lines.Err(), errors.New("empty file"))
	}
	if header := strings.TrimSpace(lines.Text()); header != date.Format("20060102") {
		return fmt.Errorf("%w: it is of %q", errDamaged, header)
	}
	invalid := 0
	for n := 2; lines.Scan(); n++ {
		line := strings.TrimSpace(lines.Text())
		if line == "" {
			continue
		}
		// A few odd tickers, such as "AZZAM50,5", are left out, not many.
		if ticker, _, _ := strings.Cut(line, ";"); !validTicker.MatchString(ticker) {
			if invalid++; invalid > maxInvalidTickers {
				return fmt.Errorf("%w: more than %d invalid tickers", errDamaged, maxInvalidTickers)
			}
			continue
		}
		if err := parsePremium(line, merged, order); err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
	}
	return lines.Err()
}

func parsePremium(line string, merged map[string]*market.OptionReference, order *[]string) error {
	f := strings.Split(line, ";")
	if len(f) != 7 || !validTicker.MatchString(f[0]) {
		return errDamaged
	}
	kinds := map[string]pricing.Kind{"C": pricing.Call, "V": pricing.Put}
	styles := map[string]market.Style{"A": market.American, "E": market.European}
	kind, kindOK := kinds[f[1]]
	style, styleOK := styles[f[2]]
	expiry, expiryErr := time.Parse("20060102", f[3])
	strike, strikeErr := strconv.ParseFloat(f[4], 64)
	premium, premiumErr := strconv.ParseFloat(f[5], 64)
	volatility, volatilityErr := strconv.ParseFloat(f[6], 64)
	if !kindOK || !styleOK || errors.Join(expiryErr, strikeErr, premiumErr, volatilityErr) != nil || strike <= 0 || premium < 0 || volatility < 0 {
		return errDamaged
	}
	r := reference(merged, order, f[0])
	r.Expiry, r.Kind, r.Style, r.Strike = expiry, kind, style, strike
	r.ReferencePremium = &premium
	if volatility > 0 {
		r.ReferenceVolatility = new(volatility / 100)
	}
	return nil
}

// priceRecord is the part of a record of PR that options need.
type priceRecord struct {
	Date       string `xml:"TradDt>Dt"`
	Ticker     string `xml:"SctyId>TckrSymb"`
	Attributes struct {
		OpenInterest *string `xml:"OpnIntrst"`
		Bid          *string `xml:"BestBidPric"`
		Ask          *string `xml:"BestAskPric"`
	} `xml:"FinInstrmAttrbts"`
}

// parsePriceReport reads PR as a stream. A later version overwrites the
// fields that it has, and keeps those that it lacks.
func parsePriceReport(r io.Reader, date time.Time, merged map[string]*market.OptionReference, order *[]string) error {
	// encoding/xml never loads external entities.
	decoder := xml.NewDecoder(r)
	want := date.Format(time.DateOnly)
	ofSession := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			if ofSession == 0 {
				return fmt.Errorf("%w: no record is of %s", errOtherSession, want)
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("read report: %w", err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "PricRpt" {
			continue
		}
		var record priceRecord
		if err := decoder.DecodeElement(&record, &start); err != nil {
			return fmt.Errorf("read record: %w", err)
		}
		// A few futures carry the next session in every version.
		if record.Date != want {
			continue
		}
		ofSession++
		if !validTicker.MatchString(record.Ticker) {
			continue
		}
		if err := mergePrice(reference(merged, order, record.Ticker), record); err != nil {
			return fmt.Errorf("%s: %w", record.Ticker, err)
		}
	}
}

func mergePrice(r *market.OptionReference, record priceRecord) error {
	a := record.Attributes
	if a.OpenInterest != nil {
		n, err := strconv.ParseInt(strings.TrimSpace(*a.OpenInterest), 10, 64)
		if err != nil || n < 0 {
			return errDamaged
		}
		r.OpenInterest = &n
	}
	for _, field := range []struct {
		text *string
		into **float64
	}{{a.Bid, &r.Bid}, {a.Ask, &r.Ask}} {
		if field.text == nil {
			continue
		}
		// Spreads of rates can have negative offers.
		v, err := strconv.ParseFloat(strings.TrimSpace(*field.text), 64)
		if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
			return errDamaged
		}
		*field.into = &v
	}
	return nil
}
