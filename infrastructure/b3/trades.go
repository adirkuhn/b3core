package b3

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/internal/fetch"
)

// Limits far above the size of real files, which have up to 160 MB and 1.2 GB.
const (
	maxTradeDownload = 600 << 20
	maxTradeFile     = 6 << 30
	maxTradeLine     = 4096
)

// The columns that are read of a trade file. The header must have all of them
// in this place.
const (
	tradeDay = iota
	tradeTicker
	tradeAction
	tradePrice
	tradeQuantity
	tradeTime
	tradeID
	tradeSession
	tradeDate
	tradeColumns
)

const tradeHeader = "DataReferencia;CodigoInstrumento;AcaoAtualizacao;PrecoNegocio;QuantidadeNegociada;HoraFechamento;" +
	"CodigoIdentificadorNegocio;TipoSessaoPregao;DataNegocio;"

// moment orders trades: by time, and by number within a millisecond.
type moment struct {
	time int
	id   int64
}

func (m moment) before(other moment) bool {
	return m.time < other.time || m.time == other.time && m.id < other.id
}

// candle collects trades in any order. Prices are thousandths of a real.
type candle struct {
	first, last            moment
	open, high, low, close int64
	trades                 int
	quantity, volume       int64
}

func (c *candle) add(at moment, price, quantity int64) {
	if c.trades == 0 || at.before(c.first) {
		c.first, c.open = at, price
	}
	if c.trades == 0 || c.last.before(at) {
		c.last, c.close = at, price
	}
	if c.trades == 0 {
		c.high, c.low = price, price
	}
	c.high, c.low = max(c.high, price), min(c.low, price)
	c.trades, c.quantity, c.volume = c.trades+1, c.quantity+quantity, c.volume+price*quantity
}

// Intraday returns the candles of the given assets in a session, built from
// all trades, or ErrNotPublished.
func (c Client) Intraday(ctx context.Context, date time.Time, tickers []string) (days []market.IntradayDay, err error) {
	// The file is too large to hold in memory.
	file, err := os.CreateTemp("", "trades-*.zip")
	if err != nil {
		return nil, fmt.Errorf("store trades: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close(), os.Remove(file.Name())) }()
	size, err := c.trades.Save(ctx, c.hosts.Trades+"/rapinegocios/tickercsv/"+date.Format(time.DateOnly), file)
	if errors.Is(err, fetch.ErrNotFound) || err == nil && size == 0 {
		return nil, market.ErrNotPublished
	}
	if err != nil {
		return nil, err
	}
	archive, err := zip.NewReader(file, size)
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	if len(archive.File) != 1 {
		return nil, fmt.Errorf("archive has %d files, want 1", len(archive.File))
	}
	err = readVersion(archive.File[0], maxTradeFile, func(r io.Reader) (err error) {
		days, err = parseTrades(r, date, tickers)
		return err
	})
	return days, err
}

func parseTrades(r io.Reader, date time.Time, tickers []string) ([]market.IntradayDay, error) {
	lines := bufio.NewScanner(r)
	lines.Buffer(make([]byte, maxTradeLine), maxTradeLine)
	if !lines.Scan() || !bytes.HasPrefix(lines.Bytes(), []byte(tradeHeader)) {
		return nil, fmt.Errorf("%w: unknown header of trades", errDamaged)
	}
	candles := make(map[string]map[int]*candle, len(tickers))
	for _, ticker := range tickers {
		candles[ticker] = map[int]*candle{}
	}
	day := []byte(date.Format(time.DateOnly))
	var fields [tradeColumns][]byte
	for n := 2; lines.Scan(); n++ {
		if !cut(lines.Bytes(), &fields) || !bytes.Equal(fields[tradeDay], day) {
			return nil, fmt.Errorf("%w: line %d of trades", errDamaged, n)
		}
		found, ok := candles[string(fields[tradeTicker])]
		// The regular session only, as in the daily bars. Settlements of the day
		// before and cancelled trades are in the file too.
		if !ok || string(fields[tradeAction]) != "0" || string(fields[tradeSession]) != "1" || !bytes.Equal(fields[tradeDate], day) {
			continue
		}
		at, minute, okTime := tradeMoment(fields[tradeTime], fields[tradeID])
		price, okPrice := thousandths(fields[tradePrice])
		quantity, err := strconv.ParseInt(string(fields[tradeQuantity]), 10, 40)
		if !okTime || !okPrice || err != nil || quantity <= 0 {
			return nil, fmt.Errorf("%w: line %d of trades", errDamaged, n)
		}
		slot := minute - minute%market.IntradayMinutes
		if found[slot] == nil {
			found[slot] = &candle{}
		}
		found[slot].add(at, price, quantity)
	}
	if err := lines.Err(); err != nil {
		return nil, fmt.Errorf("read trades: %w", err)
	}
	var days []market.IntradayDay
	for _, ticker := range tickers {
		if found := candles[ticker]; len(found) > 0 {
			days = append(days, market.IntradayDay{Ticker: ticker, Bars: toIntraday(date, found)})
		}
	}
	return days, nil
}

func toIntraday(date time.Time, candles map[int]*candle) []market.IntradayBar {
	bars := make([]market.IntradayBar, 0, len(candles))
	for minute, c := range candles {
		bars = append(bars, market.IntradayBar{Start: calendar.At(date, minute), Open: reais(c.open), High: reais(c.high), Low: reais(c.low),
			Close: reais(c.close), Trades: c.trades, Quantity: c.quantity, Volume: reais(c.volume)})
	}
	slices.SortFunc(bars, func(a, b market.IntradayBar) int { return a.Start.Compare(b.Start) })
	return bars
}

func reais(thousandths int64) float64 { return float64(thousandths) / 1000 }

// cut splits the first columns of a line without copying them.
func cut(line []byte, fields *[tradeColumns][]byte) bool {
	for i := range fields {
		end := bytes.IndexByte(line, ';')
		if end < 0 {
			return false
		}
		fields[i], line = line[:end], line[end+1:]
	}
	return true
}

// tradeMoment reads a time such as 100334569, which is 10:03:34.569.
func tradeMoment(clock, id []byte) (at moment, minute int, ok bool) {
	t, err := strconv.ParseUint(string(clock), 10, 32)
	number, idErr := strconv.ParseInt(string(id), 10, 64)
	hours, minutes := int(t/10_000_000), int(t/100_000%100)
	return moment{int(t), number}, hours*60 + minutes, err == nil && idErr == nil && len(clock) == 9 && hours < 24 && minutes < 60
}

// thousandths reads a price with three decimals, such as 13,565.
func thousandths(price []byte) (int64, bool) {
	whole, decimals, found := bytes.Cut(price, []byte(","))
	if !found || len(decimals) != 3 {
		return 0, false
	}
	units, err := strconv.ParseUint(string(whole), 10, 31)
	rest, restErr := strconv.ParseUint(string(decimals), 10, 31)
	value := int64(units)*1000 + int64(rest)
	return value, err == nil && restErr == nil && value > 0
}
