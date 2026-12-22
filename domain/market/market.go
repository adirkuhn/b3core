// Package market describes equities, options and their prices.
package market

import (
	"errors"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/urn"
)

var (
	// ErrAssetNotFound means that no such asset has been imported.
	ErrAssetNotFound = errors.New("market: asset not found")
	// ErrOutdatedPrices means that the last prices of an asset are too old to
	// build a position on.
	ErrOutdatedPrices = errors.New("market: the last prices are outdated")
	// ErrOptionNotFound means that no such option has been imported.
	ErrOptionNotFound = errors.New("market: option not found")
	// ErrNotPublished means that the source has no data for the day, or not yet.
	ErrNotPublished = errors.New("market: not published")
	// ErrNoRate means that there is no recent risk-free rate.
	ErrNoRate = errors.New("market: no recent risk-free rate")
)

// AssetKind groups the assets.
type AssetKind string

// The kinds of assets.
const (
	Stock AssetKind = "stock"
	Fund  AssetKind = "fund"
	BDR   AssetKind = "bdr"
	Index AssetKind = "index"
)

// Style tells when an option can be exercised.
type Style string

// The exercise styles.
const (
	American Style = "american"
	European Style = "european"
)

// Asset is an equity that options can be based on.
type Asset struct {
	Ticker string
	ISIN   string
	Name   string
	// Class is the share class and listing segment, such as "PN N2".
	Class string
	Kind  AssetKind
}

// AssetURI returns the canonical URI of an asset.
func AssetURI(ticker string) string { return urn.Prefix + "asset:" + ticker }

// OptionURI returns the canonical URI of an option. B3 reuses tickers, so the
// expiry is part of the identity.
func OptionURI(ticker string, expiry time.Time) string {
	return urn.Prefix + "option:" + ticker + ":" + expiry.Format(time.DateOnly)
}

// AssetBar is an asset with the trading of one session.
type AssetBar struct {
	Asset
	chart.Bar
	Average  float64
	Trades   int
	Quantity int64
	// Volatility is the implied volatility at the money, if known.
	Volatility *float64
	// Change since the previous close, such as 0.01 for 1%, and the last
	// closes, oldest first. Only lists of assets fill them.
	Change *float64
	Closes []float64
}

// Valuation is what the pricing model says about an option.
type Valuation struct {
	Volatility float64
	pricing.Greeks
}

// OptionQuote is the trading of one option in one session.
type OptionQuote struct {
	Ticker         string
	Expiry         time.Time
	Date           time.Time
	Underlying     string
	UnderlyingISIN string
	Kind           pricing.Kind
	Style          Style
	Strike         float64
	Open           float64
	High           float64
	Low            float64
	Close          float64
	// Bid and Ask are nil when nobody offered at the close.
	Bid      *float64
	Ask      *float64
	Trades   int
	Quantity int64
	Volume   float64
	// Spot is the close of the underlying asset.
	Spot float64
	// Valuation is nil when no volatility explains the price.
	Valuation *Valuation
	// OpenInterest, ReferencePremium and ReferenceVolatility come from the
	// files of B3, and are nil until those are imported.
	OpenInterest        *int64
	ReferencePremium    *float64
	ReferenceVolatility *float64
}

// Day is everything that was traded in one session.
type Day struct {
	Date    time.Time
	Assets  []AssetBar
	Options []OptionQuote
}

// Rate is the yearly risk-free rate of a day, such as 0.1365 for 13.65%.
type Rate struct {
	Date  time.Time
	Selic float64
	CDI   *float64
}

// DelayedQuote is a price of the current session, at least 15 minutes old.
type DelayedQuote struct {
	Ticker string
	Price  float64
	Open   float64
	High   float64
	Low    float64
	// Change is relative to the previous close, such as 0.01 for 1%.
	Change    float64
	FetchedAt time.Time
}

// ReferenceFile is a file of B3 besides the daily prices.
type ReferenceFile string

const (
	// PremiumFile (PE) has the reference premium and volatility of equity
	// options, also of those that were not traded.
	PremiumFile ReferenceFile = "PE"
	// PriceReport (PR) has the open interest and the best offers of every
	// instrument.
	PriceReport ReferenceFile = "PR"
	// TradeFile has every trade of a session, for the intraday candles.
	TradeFile ReferenceFile = "TRADES"
)

// FirstSession returns the first session that B3 still has a file of, or
// zero when the file has no fixed start. B3 answers an empty archive before.
func (f ReferenceFile) FirstSession() time.Time {
	switch f {
	case PremiumFile:
		return calendar.Date(2016, time.November, 4)
	case PriceReport:
		return calendar.Date(2018, time.January, 2)
	}
	return time.Time{}
}

// OptionReference is what one file of B3 reports about an option in a
// session. Each file fills only some fields, and the others stay empty.
type OptionReference struct {
	Ticker string
	// Expiry, Kind, Style and Strike are zero when the file does not name them.
	Expiry time.Time
	Kind   pricing.Kind
	Style  Style
	Strike float64
	// OpenInterest is the number of open contracts.
	OpenInterest *int64
	Bid          *float64
	Ask          *float64
	// ReferencePremium and ReferenceVolatility are what B3 uses for margins,
	// also for options that were not traded. The volatility is a fraction per
	// year, such as 0.3 for 30%.
	ReferencePremium    *float64
	ReferenceVolatility *float64
}
