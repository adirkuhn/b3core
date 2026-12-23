// Package b3 reads the public data of the Brazilian exchange.
package b3

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

const (
	recordLength = 245
	compactDate  = "20060102"

	cashMarket = "010"
	callMarket = "070"
	putMarket  = "080"
)

var (
	errDamaged = errors.New("b3: damaged file")
	// errOtherSession is a version of a file with no record of the session.
	errOtherSession = fmt.Errorf("%w: of another session", errDamaged)

	validTicker = regexp.MustCompile(`^[A-Z0-9]{5,12}$`)

	// kinds maps the BDI codes of the cash market that are imported. Others are
	// rights, receipts and the like, which are not analysed.
	kinds = map[string]market.AssetKind{
		"02": market.Stock, "05": market.Stock, "06": market.Stock, "07": market.Stock, "08": market.Stock,
		"12": market.Fund, "13": market.Fund, "14": market.Fund,
		"34": market.BDR, "35": market.BDR, "36": market.BDR,
	}
)

// Parse reads a COTAHIST file of one day. It rejects incomplete files and files
// of several days. The day is that of the records, because the header can name
// the day after, when B3 wrote the file.
func Parse(r io.Reader) (market.Day, error) {
	var day market.Day
	err := parseDays(r, false, func(d market.Day) error {
		if !day.Date.IsZero() {
			return fmt.Errorf("%w: records of several days", errDamaged)
		}
		day = d
		return nil
	})
	if err != nil {
		return market.Day{}, err
	}
	return day, nil
}

// ParseYear reads the annual COTAHIST file of a year and passes each session
// to each, in order of date. B3 does not order the file by date, and the
// records of a day come in several blocks, so read gives the file once per
// month that has records: a month, not the year, has to fit in memory. The
// first pass checks the whole file, so that nothing is passed on from a
// damaged one. Records in the form of the years before 1998 are left out: an
// asset then had a code like "PET 2", which no ticker of today continues.
func ParseYear(read func(func(io.Reader) error) error, year int, each func(market.Day) error) error {
	var months [13]bool
	check := func(n int, date time.Time, r *record) error {
		if date.Year() != year {
			return fmt.Errorf("%w: records of %s in the file of %d", errDamaged, date.Format(time.DateOnly), year)
		}
		months[date.Month()] = true
		var scratch market.Day
		r.addTo(&scratch)
		return r.failure(n)
	}
	if err := read(func(r io.Reader) error { return scan(r, true, nil, check) }); err != nil {
		return err
	}
	for month := time.January; month <= time.December; month++ {
		if !months[month] {
			continue
		}
		days := map[time.Time]*market.Day{}
		inMonth := func(date time.Time) bool { return date.Month() == month }
		gather := func(n int, date time.Time, r *record) error {
			day, ok := days[date]
			if !ok {
				day = &market.Day{Date: date}
				days[date] = day
			}
			r.addTo(day)
			return r.failure(n)
		}
		if err := read(func(r io.Reader) error { return scan(r, true, inMonth, gather) }); err != nil {
			return err
		}
		for _, date := range slices.SortedFunc(maps.Keys(days), time.Time.Compare) {
			if err := each(*days[date]); err != nil {
				return err
			}
		}
	}
	return nil
}

// parseDays reads a COTAHIST file whose records are ordered by day and passes
// each day to each once its records end. The trailer must count the records.
// An old file leaves out the records that cannot be read as today's.
func parseDays(r io.Reader, old bool, each func(market.Day) error) error {
	var day market.Day
	records, invalid := 0, 0
	err := scan(r, old, nil, func(n int, date time.Time, r *record) error {
		records++
		if !date.Equal(day.Date) {
			if !day.Date.IsZero() {
				if !date.After(day.Date) {
					return fmt.Errorf("%w: record %d: records out of order", errDamaged, n+1)
				}
				if err := each(day); err != nil {
					return err
				}
			}
			day = market.Day{Date: date}
		}
		r.addTo(&day)
		if r.invalid {
			invalid++
		}
		return r.failure(n)
	})
	if err != nil {
		return err
	}
	// A file of today leaves out a few odd tickers, but not many.
	if !old && invalid > 0 && (invalid > maxInvalidTickers || invalid*20 >= records) {
		return fmt.Errorf("%w: %d of %d records have an invalid ticker", errDamaged, invalid, records)
	}
	return each(day)
}

// maxInvalidTickers is how many records with an invalid ticker a file of one
// day may leave out, such as the option "AZZAM50,5" of 2025-11-14.
const maxInvalidTickers = 10

// scan checks the header, the length of each record and the trailer of a
// COTAHIST file, and passes each record with its date to add. A record whose
// date keep rejects, read from its bytes, is counted but not decoded. add is
// called before the trailer is read.
func scan(r io.Reader, old bool, keep func(time.Time) bool, add func(n int, date time.Time, r *record) error) error {
	lines := bufio.NewScanner(r)
	if !lines.Scan() || !strings.HasPrefix(lines.Text(), "00COTAHIST") {
		return fmt.Errorf("%w: no header", errDamaged)
	}
	for n := 0; lines.Scan(); n++ {
		raw := lines.Bytes()
		if keep != nil && len(raw) >= 10 && string(raw[:2]) == "01" {
			if date, err := time.Parse(compactDate, string(raw[2:10])); err == nil && !keep(date) {
				continue
			}
		}
		line := decode(raw)
		if len(line) != recordLength {
			return fmt.Errorf("%w: record %d has %d columns", errDamaged, n+1, len(line))
		}
		record := record{columns: line, old: old}
		if record.text(1, 2) == "99" {
			// Older files count the header and the trailer too.
			total := record.number(32, 42)
			if n == 0 || total != int64(n) && total != int64(n)+2 || record.err != nil {
				return fmt.Errorf("%w: trailer does not match %d records", errDamaged, n)
			}
			return nil
		}
		date := record.date(3, 10)
		if err := record.failure(n); err != nil {
			return err
		}
		if err := add(n, date, &record); err != nil {
			return err
		}
	}
	return errors.Join(fmt.Errorf("%w: no trailer", errDamaged), lines.Err())
}

// decode returns the characters of a line, which take one column each. Most
// lines are in Latin-1, but B3 also mixes in some in UTF-8.
func decode(line []byte) []rune {
	if utf8.Valid(line) {
		return []rune(string(line))
	}
	chars := make([]rune, len(line))
	for i, b := range line {
		chars[i] = charmap.ISO8859_1.DecodeByte(b)
	}
	return chars
}

// record gives access to the columns, counted from 1 as in the B3 manual. It
// keeps the first error.
type record struct {
	columns []rune
	err     error
	// old leaves out the records that a file of today would not have.
	old bool
	// invalid marks a record left out for its ticker.
	invalid bool
}

// failure is the error of the record, as record n of the file.
func (r *record) failure(n int) error {
	if r.err != nil {
		return fmt.Errorf("%w: record %d: %w", errDamaged, n+1, r.err)
	}
	return nil
}

func (r *record) text(from, to int) string {
	return strings.TrimSpace(string(r.columns[from-1 : to]))
}

func (r *record) number(from, to int) int64 {
	n, err := strconv.ParseUint(r.text(from, to), 10, 63)
	if err != nil && r.err == nil {
		r.err = err
	}
	return int64(n)
}

func (r *record) date(from, to int) time.Time {
	d, err := time.Parse(compactDate, r.text(from, to))
	if err != nil && r.err == nil {
		r.err = err
	}
	return d
}

func (r *record) addTo(day *market.Day) {
	kind, listed := kinds[r.text(11, 12)]
	segment := r.text(25, 27)
	isOption := segment == callMarket || segment == putMarket
	if !isOption && (segment != cashMarket || !listed) {
		return
	}
	ticker, isin := r.text(13, 24), r.text(231, 242)
	if !validTicker.MatchString(ticker) {
		r.invalid = true
		return
	}
	// Prices of an index are in points, whatever the factor says.
	factor := float64(r.number(211, 217))
	if len(isin) == 12 && isin[6:9] == "IND" {
		kind, factor = market.Index, 1
	}
	if factor == 0 {
		r.err = errors.New("price factor is zero")
		return
	}
	price := func(from, to int) float64 { return float64(r.number(from, to)) / 100 / factor }
	offer := func(from, to int) *float64 {
		if p := price(from, to); p > 0 {
			return &p
		}
		return nil
	}
	bar := chart.Bar{Date: day.Date, Open: price(57, 69), High: price(70, 82), Low: price(83, 95), Close: price(109, 121),
		Volume: float64(r.number(171, 188)) / 100}
	trades, quantity := int(r.number(148, 152)), r.number(153, 170)
	if !isOption {
		// A share can be filed with an average but no close (BGIP4 on
		// 2021-05-18): there is no bar to store, and the day goes on.
		if bar.Close <= 0 {
			return
		}
		bar.Distribution = int(r.number(243, 245))
		asset := market.AssetBar{
			Asset: market.Asset{Ticker: ticker, ISIN: isin, Name: r.text(28, 39), Kind: kind,
				Class: strings.Join(strings.Fields(r.text(40, 49)), " ")},
			Bar: bar, Average: price(96, 108), Trades: trades, Quantity: quantity,
		}
		// B3 can list an asset again with its ex-rights mark. The last row counts.
		if i := slices.IndexFunc(day.Assets, func(a market.AssetBar) bool { return a.Ticker == ticker }); i >= 0 {
			day.Assets[i] = asset
		} else {
			day.Assets = append(day.Assets, asset)
		}
		return
	}
	// An option quoted per many shares can be worth less than the smallest
	// stored price, 0.0001. The price in the file is in centavos.
	if float64(r.number(109, 121))*100 < factor {
		return
	}
	strike := price(189, 201)
	if kind == market.Index {
		// Some index options have no strike in reais, but all have one in points.
		strike = float64(r.number(218, 230)) / 1e6
	}
	if strike == 0 {
		if !r.old {
			r.err = errors.New("option without a strike")
		}
		return
	}
	option := market.OptionQuote{
		Ticker: ticker, Expiry: r.date(203, 210), Date: day.Date, UnderlyingISIN: isin,
		Kind: pricing.Call, Style: market.American, Strike: strike,
		Open: bar.Open, High: bar.High, Low: bar.Low, Close: bar.Close, Bid: offer(122, 134), Ask: offer(135, 147),
		Trades: trades, Quantity: quantity, Volume: bar.Volume,
	}
	if segment == putMarket {
		option.Kind = pricing.Put
	}
	// The short name is the root of the ticker, then E for European exercise.
	if r.text(32, 32) == "E" {
		option.Style = market.European
	}
	day.Options = append(day.Options, option)
}
