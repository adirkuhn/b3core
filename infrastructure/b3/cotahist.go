// Package b3 reads the public data of the Brazilian exchange.
package b3

import (
	"bufio"
	"errors"
	"fmt"
	"io"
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
// to each, in order, so that a year never has to fit in memory. It stops at
// the first error, and rejects records of another year or out of order.
// Records in the form of the years before 1998 are left out: an asset then
// had a code like "PET 2", which no ticker of today continues.
func ParseYear(r io.Reader, year int, each func(market.Day) error) error {
	return parseDays(r, true, func(day market.Day) error {
		if day.Date.Year() != year {
			return fmt.Errorf("%w: records of %s in the file of %d", errDamaged, day.Date.Format(time.DateOnly), year)
		}
		return each(day)
	})
}

// parseDays reads a COTAHIST file whose records are ordered by day and passes
// each day to each once its records end. The trailer must count the records.
// An old file leaves out the records that cannot be read as today's.
func parseDays(r io.Reader, old bool, each func(market.Day) error) error {
	lines := bufio.NewScanner(r)
	if !lines.Scan() || !strings.HasPrefix(lines.Text(), "00COTAHIST") {
		return fmt.Errorf("%w: no header", errDamaged)
	}
	var day market.Day
	for n := 0; lines.Scan(); n++ {
		line := decode(lines.Bytes())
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
			return each(day)
		}
		if date := record.date(3, 10); record.err == nil && !date.Equal(day.Date) {
			if n > 0 {
				if !date.After(day.Date) {
					return fmt.Errorf("%w: record %d: records out of order", errDamaged, n+1)
				}
				if err := each(day); err != nil {
					return err
				}
			}
			day = market.Day{Date: date}
		}
		record.addTo(&day)
		if record.err != nil {
			return fmt.Errorf("%w: record %d: %w", errDamaged, n+1, record.err)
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
		if !r.old {
			r.err = errors.New("invalid ticker")
		}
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
