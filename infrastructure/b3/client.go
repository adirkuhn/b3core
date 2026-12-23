package b3

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/internal/fetch"
)

// Limits far above the size of real files, which have about 0.6 and 4 MB.
const (
	maxDownload = 50 << 20
	maxFile     = 200 << 20
	// An annual file packs about 90 MB in 2025 and unpacks to about seven
	// times that. It is read as a stream.
	maxYearDownload = 400 << 20
	maxYearFile     = 4 << 30
)

// Hosts are the origins that serve the data.
type Hosts struct {
	Files    string
	Quotes   string
	Sessions string
	Trades   string
}

// Public contains the real hosts. They are not configurable at runtime, so
// that nobody can direct requests to an internal host.
var Public = Hosts{Files: "https://bvmf.bmfbovespa.com.br", Quotes: "https://cotacao.b3.com.br", Sessions: "https://www.b3.com.br",
	Trades: "https://arquivos.b3.com.br"}

// Client downloads market data.
type Client struct {
	hosts  Hosts
	files  fetch.Client
	years  fetch.Client
	trades fetch.Client
	api    fetch.Client
}

// NewClient returns a client for the given hosts.
func NewClient(hosts Hosts) Client {
	return Client{hosts: hosts, files: fetch.New(2*time.Minute, maxDownload),
		years: fetch.New(15*time.Minute, maxYearDownload), trades: fetch.New(10*time.Minute, maxTradeDownload),
		api: fetch.New(10*time.Second, 1<<20)}
}

// Daily returns the trading of a session, or ErrNotPublished.
func (c Client) Daily(ctx context.Context, date time.Time) (market.Day, error) {
	archive, err := c.files.Get(ctx, c.hosts.Files+"/InstDados/SerHist/COTAHIST_D"+date.Format("02012006")+".ZIP")
	if errors.Is(err, fetch.ErrNotFound) {
		return market.Day{}, market.ErrNotPublished
	}
	if err != nil {
		return market.Day{}, err
	}
	data, err := unzip(archive)
	if err != nil {
		return market.Day{}, err
	}
	day, err := Parse(bytes.NewReader(data))
	if err == nil && !day.Date.Equal(date) {
		return market.Day{}, fmt.Errorf("%w: it is of %s", errDamaged, day.Date.Format(time.DateOnly))
	}
	return day, err
}

// Year passes each session of the annual file of a year to each, in order,
// or returns ErrNotPublished.
func (c Client) Year(ctx context.Context, year int, each func(market.Day) error) error {
	archive, err := c.years.Get(ctx, fmt.Sprintf("%s/InstDados/SerHist/COTAHIST_A%d.ZIP", c.hosts.Files, year))
	if errors.Is(err, fetch.ErrNotFound) {
		return market.ErrNotPublished
	}
	if err != nil {
		return err
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return fmt.Errorf("open archive: %w", err)
	}
	if len(reader.File) != 1 {
		return fmt.Errorf("archive has %d files, want 1", len(reader.File))
	}
	passes := func(read func(io.Reader) error) error { return readVersion(reader.File[0], maxYearFile, read) }
	return ParseYear(passes, year, each)
}

// unzip returns the only file of an archive. It never uses the file name.
func unzip(archive []byte) (data []byte, err error) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	if len(reader.File) != 1 {
		return nil, fmt.Errorf("archive has %d files, want 1", len(reader.File))
	}
	file, err := reader.File[0].Open()
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return fetch.ReadAll(file, maxFile)
}

// Quote returns the delayed quote of an asset, or ErrNotPublished.
func (c Client) Quote(ctx context.Context, ticker string) (market.DelayedQuote, error) {
	if !validTicker.MatchString(ticker) {
		return market.DelayedQuote{}, errors.New("b3: invalid ticker")
	}
	body, err := c.api.Get(ctx, c.hosts.Quotes+"/mds/api/v1/instrumentQuotation/"+ticker)
	if err != nil {
		return market.DelayedQuote{}, err
	}
	var answer struct {
		BizSts struct {
			Cd string `json:"cd"`
		}
		Trad []struct {
			Scty struct {
				SctyQtn struct {
					Open   float64 `json:"opngPric"`
					Low    float64 `json:"minPric"`
					High   float64 `json:"maxPric"`
					Price  float64 `json:"curPrc"`
					Change float64 `json:"prcFlcn"`
				}
				Symbol string `json:"symb"`
			} `json:"scty"`
		}
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return market.DelayedQuote{}, fmt.Errorf("decode quote: %w", err)
	}
	if answer.BizSts.Cd != "OK" || len(answer.Trad) == 0 || answer.Trad[0].Scty.Symbol != ticker || answer.Trad[0].Scty.SctyQtn.Price <= 0 {
		return market.DelayedQuote{}, market.ErrNotPublished
	}
	q := answer.Trad[0].Scty.SctyQtn
	return market.DelayedQuote{Ticker: ticker, Price: q.Price, Open: q.Open, High: q.High, Low: q.Low, Change: q.Change / 100,
		FetchedAt: time.Now().UTC()}, nil
}

// maxPrice is far above any real price, and fits the storage.
const maxPrice = 1e6

// Today returns the prices of the latest session by the minute, oldest first,
// or ErrNotPublished. They are as late as the quotes.
func (c Client) Today(ctx context.Context, ticker string) ([]market.MinutePrice, error) {
	if !validTicker.MatchString(ticker) {
		return nil, errors.New("b3: invalid ticker")
	}
	body, err := c.api.Get(ctx, c.hosts.Quotes+"/mds/api/v1/DailyFluctuationHistory/"+ticker)
	if err != nil {
		return nil, err
	}
	var answer struct {
		BizSts struct {
			Cd string `json:"cd"`
		}
		TradgFlr struct {
			Date string `json:"date"`
			Scty struct {
				Prices []struct {
					Price float64 `json:"closPric"`
					Time  string  `json:"dtTm"`
				} `json:"lstQtn"`
				Symbol string `json:"symb"`
			} `json:"scty"`
		}
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("decode prices of today: %w", err)
	}
	session := answer.TradgFlr
	if answer.BizSts.Cd != "OK" || session.Scty.Symbol != ticker || len(session.Scty.Prices) == 0 {
		return nil, market.ErrNotPublished
	}
	day, err := time.Parse(time.DateOnly, session.Date)
	if err != nil {
		return nil, fmt.Errorf("decode prices of today: %w", err)
	}
	prices := make([]market.MinutePrice, len(session.Scty.Prices))
	for i, p := range session.Scty.Prices {
		clock, err := time.Parse(time.TimeOnly, p.Time)
		if err != nil {
			return nil, fmt.Errorf("decode prices of today: %w", err)
		}
		if p.Price <= 0 || p.Price > maxPrice {
			return nil, fmt.Errorf("b3: impossible price at %s", p.Time)
		}
		prices[i] = market.MinutePrice{At: calendar.At(day, clock.Hour()*60+clock.Minute()), Price: p.Price}
	}
	slices.SortStableFunc(prices, func(a, b market.MinutePrice) int { return a.At.Compare(b.At) })
	return prices, nil
}
