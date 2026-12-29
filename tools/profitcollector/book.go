package main

import (
	"math"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // Windows has no zone database for Go
)

// Fields are the fields of Profit that the collector reads for each ticker.
var Fields = []string{"DAT", "HOR", "ULT", "ABE", "MAX", "MIN", "FEC", "OCP", "OVD", "NEG", "VOL"}

// refreshEvery is how often a ticker that did not change is sent again, so
// that b3core, which prices only quotes of the last fifteen minutes, keeps it.
const refreshEvery = 5 * time.Minute

var b3Time = mustZone("America/Sao_Paulo")

func mustZone(name string) *time.Location {
	zone, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return zone
}

// Quote is a quote as b3core takes it. A nil field is one Profit did not
// have, such as the bid of an option nobody offers.
type Quote struct {
	Ticker        string     `json:"ticker"`
	Last          *float64   `json:"last"`
	Bid           *float64   `json:"bid"`
	Ask           *float64   `json:"ask"`
	Open          *float64   `json:"open"`
	High          *float64   `json:"high"`
	Low           *float64   `json:"low"`
	PreviousClose *float64   `json:"previous_close"`
	Trades        *int64     `json:"trades"`
	Volume        *float64   `json:"volume"`
	TradedAt      *time.Time `json:"traded_at"`
	QuotedAt      time.Time  `json:"quoted_at"`
	// FreshFor is in seconds, only for a quote of a round of weeklies.
	FreshFor int `json:"fresh_for,omitempty"`
}

// Pending is a quote to send, with what the book needs to know it was sent.
type Pending struct {
	Quote   Quote
	version int
	at      time.Time
}

type entry struct {
	values  map[string]any
	version int
	sent    int
	sentAt  time.Time
}

// Book keeps the latest value of each field of each ticker that Profit sent,
// and which of them b3core has. It is safe for the thread of COM and the one
// that pushes.
type Book struct {
	mu      sync.Mutex
	tickers map[string]*entry
}

// NewBook returns an empty book.
func NewBook() *Book { return &Book{tickers: map[string]*entry{}} }

// Apply records a value of a field, as RTD gave it.
func (b *Book) Apply(ticker, field string, value any, _ time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.tickers[ticker]
	if !ok {
		e = &entry{values: map[string]any{}}
		b.tickers[ticker] = e
	}
	if old, ok := e.values[field]; ok && old == value {
		return
	}
	e.values[field] = value
	e.version++
}

// Keep forgets the tickers outside a list.
func (b *Book) Keep(tickers []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	keep := make(map[string]bool, len(tickers))
	for _, t := range tickers {
		keep[t] = true
	}
	for t := range b.tickers {
		if !keep[t] {
			delete(b.tickers, t)
		}
	}
}

// Pending returns, by ticker, at most limit quotes that changed since b3core
// took them or that it took more than five minutes ago. Each is stamped now:
// RTD keeps every value current while Profit is connected.
func (b *Book) Pending(now time.Time, limit int) []Pending {
	b.mu.Lock()
	defer b.mu.Unlock()
	tickers := make([]string, 0, len(b.tickers))
	for t := range b.tickers {
		tickers = append(tickers, t)
	}
	return b.pending(now, limit, tickers)
}

// PendingOf is Pending of some tickers only.
func (b *Book) PendingOf(now time.Time, limit int, tickers []string) []Pending {
	b.mu.Lock()
	defer b.mu.Unlock()
	known := make([]string, 0, len(tickers))
	for _, t := range tickers {
		if _, ok := b.tickers[t]; ok {
			known = append(known, t)
		}
	}
	return b.pending(now, limit, known)
}

// HasPending tells whether one of some tickers has a quote to send.
func (b *Book) HasPending(now time.Time, tickers []string) bool {
	return len(b.PendingOf(now, 1, tickers)) > 0
}

func (b *Book) pending(now time.Time, limit int, tickers []string) []Pending {
	tickers = slices.Clone(tickers)
	slices.Sort(tickers)
	tickers = slices.Compact(tickers)
	var out []Pending
	for _, t := range tickers {
		if len(out) == limit {
			break
		}
		e := b.tickers[t]
		if e.version == e.sent && now.Sub(e.sentAt) < refreshEvery {
			continue
		}
		if q, ok := quoteOf(t, e.values, now); ok {
			out = append(out, Pending{Quote: q, version: e.version, at: now})
		}
	}
	return out
}

// Ack records that b3core took the quotes of a push.
func (b *Book) Ack(sent []Pending) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, p := range sent {
		if e, ok := b.tickers[p.Quote.Ticker]; ok {
			e.sent, e.sentAt = p.version, p.at
		}
	}
}

func quoteOf(ticker string, v map[string]any, now time.Time) (Quote, bool) {
	q := Quote{Ticker: ticker, QuotedAt: now.UTC(), Last: price(v["ULT"]), Bid: price(v["OCP"]), Ask: price(v["OVD"]), Open: price(v["ABE"]),
		High: price(v["MAX"]), Low: price(v["MIN"]), PreviousClose: price(v["FEC"]), Volume: volume(v["VOL"]), Trades: whole(v["NEG"]),
		TradedAt: tradedAt(v["DAT"], v["HOR"], now)}
	return q, q.Last != nil || q.Bid != nil || q.Ask != nil
}

// number reads a number of RTD, which comes as a float, an integer or a text.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	}
	return 0, false
}

// price is a price in cents, and nil when Profit has none: zero, empty or a
// dash.
func price(v any) *float64 {
	n, ok := number(v)
	if !ok || !(n > 0) || n > 1e6 {
		return nil
	}
	return new(math.Round(n*100) / 100)
}

func volume(v any) *float64 {
	n, ok := number(v)
	if !ok || n < 0 || n > 1e15 || math.IsNaN(n) {
		return nil
	}
	return new(math.Round(n*100) / 100)
}

func whole(v any) *int64 {
	n, ok := number(v)
	if !ok || n < 0 || n > 1e12 {
		return nil
	}
	return new(int64(n))
}

// tradedWithin and tradedAhead bound the time of a last trade that b3core
// takes; past them Profit has none, such as the zero date of OLE, 30/12/1899,
// for an option that never traded.
const (
	tradedWithin = 366 * 24 * time.Hour
	tradedAhead  = time.Minute
)

// tradedAt reads DAT and HOR, which Profit gives in the time of B3, and
// leaves out a time out of reach.
func tradedAt(date, clock any, now time.Time) *time.Time {
	d, ok1 := date.(string)
	c, ok2 := clock.(string)
	if !ok1 || !ok2 {
		return nil
	}
	t, err := time.ParseInLocation("02/01/2006 15:04:05", strings.TrimSpace(d)+" "+strings.TrimSpace(c), b3Time)
	if err != nil || t.Before(now.Add(-tradedWithin)) || t.After(now.Add(tradedAhead)) {
		return nil
	}
	return new(t.UTC())
}
