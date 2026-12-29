package realtime

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// Limits of the quotes that the Profit of a user sends.
const (
	// MaxQuotes is how many quotes one push carries.
	MaxQuotes = 2000
	// QuoteAge is how old a pushed quote may be.
	QuoteAge = 10 * time.Minute
	// QuoteAhead is how far ahead of the clock a quote may be, for clocks
	// that drift.
	QuoteAhead = time.Minute
	// Fresh is how long a quote prices the watchlist, unless it was sent
	// fresh for longer or shorter.
	Fresh = 15 * time.Minute
	// MinFresh and MaxFresh bound how long a collector may say a quote stays
	// fresh: a weekly seen once a round of up to 15 minutes, and 5 more.
	MinFresh = time.Minute
	MaxFresh = 20 * time.Minute
	// MaxTickers is how many tickers a collector follows at once.
	MaxTickers = 2000
	// MaxFixed is how many of them it follows all the time: the shares, the
	// legs and the monthly options. The weeklies take turns.
	MaxFixed = 1400
	// MaxStored is how many tickers of a user b3core keeps, so that a round
	// of weeklies fits and a key still cannot fill the database.
	MaxStored = 4000
	// MaxHistory is the most quotes of one ticker a read returns: a session
	// of minutes and more.
	MaxHistory = 600
	// tradedWithin bounds the time of the last trade of a ticker.
	tradedWithin = 366 * 24 * time.Hour
	maxVolume    = 1e15
)

// Profit is the source of the quotes: the Profit Pro of the user, through
// its RTD server.
const Profit = "profit"

var (
	optionTicker = regexp.MustCompile(`^[A-Z][A-Z0-9]{3}[A-X][0-9]{1,4}(W[0-9]|[A-Z])?$`)
)

// IsTicker tells whether a ticker is a share or an option that a collector
// may send.
func IsTicker(t string) bool { return shareTicker.MatchString(t) || optionTicker.MatchString(t) }

// IsOption tells whether a ticker is an option.
func IsOption(t string) bool { return optionTicker.MatchString(t) }

// Quote is the latest quote of a share or option in the Profit of a user. A
// nil field is one that Profit did not have, such as the bid of an option
// nobody offers. QuotedAt is when the collector read it; TradedAt is the
// time of the last trade, which may be days before for an option.
type Quote struct {
	Ticker                                                 string
	Last, Bid, Ask, Open, High, Low, PreviousClose, Volume *float64
	Trades                                                 *int64
	TradedAt                                               *time.Time
	QuotedAt                                               time.Time
	// FreshFor is how long the quote prices; zero means Fresh.
	FreshFor time.Duration
}

// QuoteError tells which quote of a push broke a rule, the field and why. It
// is ErrInvalid.
type QuoteError struct {
	Index       int
	Field, Code string
}

func (e *QuoteError) Error() string {
	return fmt.Sprintf("realtime: quote %d: %s %s", e.Index, e.Field, e.Code)
}

// Unwrap makes a QuoteError ErrInvalid.
func (e *QuoteError) Unwrap() error { return ErrInvalid }

// check returns the field and code of the first rule the quote breaks, or
// empty ones.
func (q Quote) check(now time.Time) (string, string) {
	switch {
	case !IsTicker(q.Ticker):
		return "ticker", "INVALID_TICKER"
	case q.QuotedAt.Before(now.Add(-QuoteAge)):
		return "quoted_at", "TOO_OLD"
	case q.QuotedAt.After(now.Add(QuoteAhead)):
		return "quoted_at", "AHEAD_OF_TIME"
	}
	for field, p := range map[string]*float64{"last": q.Last, "bid": q.Bid, "ask": q.Ask, "open": q.Open, "high": q.High, "low": q.Low,
		"previous_close": q.PreviousClose} {
		if p != nil && !price(*p) {
			return field, "INVALID_PRICE"
		}
	}
	switch {
	case q.Volume != nil && !(*q.Volume >= 0 && *q.Volume <= maxVolume):
		return "volume", "INVALID_VOLUME"
	case q.Trades != nil && *q.Trades < 0:
		return "trades", "INVALID_TRADES"
	case q.FreshFor != 0 && (q.FreshFor < MinFresh || q.FreshFor > MaxFresh):
		return "fresh_for", "INVALID_FRESH_FOR"
	case !tradedInReach(q.TradedAt, now):
		return "traded_at", "OUT_OF_REACH"
	}
	return "", ""
}

func tradedInReach(at *time.Time, now time.Time) bool {
	return at == nil || !at.After(now.Add(QuoteAhead)) && !at.Before(now.Add(-tradedWithin))
}

// CleanQuotes returns the quotes with the time of a last trade out of reach
// left out: Profit gives the zero date of OLE for an option that never
// traded, and that time only informs. The quotes given are not changed.
func CleanQuotes(quotes []Quote, now time.Time) []Quote {
	out := slices.Clone(quotes)
	for i := range out {
		if !tradedInReach(out[i].TradedAt, now) {
			out[i].TradedAt = nil
		}
	}
	return out
}

// CheckQuotes returns ErrInvalid unless every quote is a recent quote of a
// share or option, once each, and the push is within MaxQuotes; a
// QuoteError names the first that is not.
func CheckQuotes(quotes []Quote, now time.Time) error {
	if len(quotes) == 0 || len(quotes) > MaxQuotes {
		return ErrInvalid
	}
	seen := make(map[string]bool, len(quotes))
	for i, q := range quotes {
		if field, code := q.check(now); code != "" {
			return &QuoteError{Index: i, Field: field, Code: code}
		}
		if seen[q.Ticker] {
			return &QuoteError{Index: i, Field: "ticker", Code: "DUPLICATE_TICKER"}
		}
		seen[q.Ticker] = true
	}
	return nil
}

// Fresh tells whether the quote may price the watchlist: read in the last
// fifteen minutes, or the time it was sent fresh for, on the same day in São
// Paulo.
func (q Quote) Fresh(now time.Time) bool {
	return !now.After(q.FreshUntil()) && calendar.Today(q.QuotedAt).Equal(calendar.Today(now))
}

// FreshUntil is the last time the quote prices, the day aside.
func (q Quote) FreshUntil() time.Time {
	if q.FreshFor > 0 {
		return q.QuotedAt.Add(q.FreshFor)
	}
	return q.QuotedAt.Add(Fresh)
}

// PriceFor is the price of a leg: the ask for a leg bought, the bid for a leg
// sold, and the last price only when nobody offers and it traded today.
func (q Quote) PriceFor(buy bool, now time.Time) (float64, bool) {
	offer := q.Bid
	if buy {
		offer = q.Ask
	}
	if offer != nil {
		return *offer, true
	}
	if q.Last != nil && q.TradedAt != nil && calendar.Today(*q.TradedAt).Equal(calendar.Today(now)) {
		return *q.Last, true
	}
	return 0, false
}

// Spread is the ask less the bid, when both are offered.
func (q Quote) Spread() (float64, bool) {
	if q.Bid == nil || q.Ask == nil {
		return 0, false
	}
	return *q.Ask - *q.Bid, true
}

// QuoteSink stores the quotes of a push: the latest of each ticker, which a
// later push of an older quote never replaces, and the last quote of each
// minute, for calculations. It is the write path of a push, so that it may
// move behind a queue.
type QuoteSink interface {
	Save(ctx context.Context, tenant, user uuid.UUID, quotes []Quote, received time.Time) error
}

// Quotes reads the quotes of a user in the transaction of a tenant.
type Quotes interface {
	// Latest returns the latest quote of each ticker found.
	Latest(ctx context.Context, user uuid.UUID, tickers []string) (map[string]Quote, error)
	// History returns the last quote of each minute of a ticker from a time,
	// oldest first, at most limit of them.
	History(ctx context.Context, user uuid.UUID, ticker string, from time.Time, limit int) ([]Quote, error)
	// Family returns the latest quotes of the tickers that start with a root,
	// quoted at a time or later, in the order of the tickers, at most limit.
	Family(ctx context.Context, user uuid.UUID, root string, since time.Time, limit int) ([]Quote, error)
	// SpreadStats measures the spread of each ticker that starts with a root
	// over its minutes from a time, in the order of the tickers, at most
	// limit of them; tickers that never had both sides are left out.
	SpreadStats(ctx context.Context, user uuid.UUID, root string, from time.Time, limit int) ([]SpreadStat, error)
	// Count returns how many tickers of a user are stored.
	Count(ctx context.Context, user uuid.UUID) (int, error)
	// Prune removes the quotes of a user read before a time.
	Prune(ctx context.Context, user uuid.UUID, before time.Time) error
}

// weekly matches the options that expire on a week other than the monthly
// one, such as PETRL394W5.
var weekly = regexp.MustCompile(`W[0-9]$`)

// IsWeekly tells an option that expires on a week other than the monthly one.
func IsWeekly(ticker string) bool { return IsOption(ticker) && weekly.MatchString(ticker) }

// AroundTheMoney picks, from a chain, the n strikes of each kind at or below
// the spot and the n above it, leaving out weekly options. The tickers come
// in order.
func AroundTheMoney(chain []market.OptionQuote, n int) []string { return around(chain, n, false) }

// WeekliesAround picks as AroundTheMoney does, but only weekly options.
func WeekliesAround(chain []market.OptionQuote, n int) []string { return around(chain, n, true) }

func around(chain []market.OptionQuote, n int, weeklies bool) []string {
	var out []string
	for _, kind := range []pricing.Kind{pricing.Call, pricing.Put} {
		var below, above []market.OptionQuote
		for _, o := range chain {
			if o.Kind != kind || weekly.MatchString(o.Ticker) != weeklies || !IsOption(o.Ticker) || !(o.Spot > 0) {
				continue
			}
			if o.Strike <= o.Spot {
				below = append(below, o)
			} else {
				above = append(above, o)
			}
		}
		byStrike := func(a, b market.OptionQuote) int { return cmp.Compare(a.Strike, b.Strike) }
		slices.SortFunc(below, byStrike)
		slices.SortFunc(above, byStrike)
		for _, o := range below[max(0, len(below)-n):] {
			out = append(out, o.Ticker)
		}
		for _, o := range above[:min(n, len(above))] {
			out = append(out, o.Ticker)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
