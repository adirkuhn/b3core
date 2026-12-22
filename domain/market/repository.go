package market

import (
	"context"
	"time"
)

// Writer stores market data in the active transaction. Storing the same data
// again replaces it.
type Writer interface {
	SaveDay(ctx context.Context, day Day) error
	SaveRates(ctx context.Context, rates []Rate) error
	// SaveQuotes ignores assets that have not been imported.
	SaveQuotes(ctx context.Context, quotes []DelayedQuote) error
	// RateOn returns the last known rate of the two weeks up to the date, or
	// ErrNoRate.
	RateOn(ctx context.Context, date time.Time) (Rate, error)
	// SessionsSince returns the imported sessions from a date on.
	SessionsSince(ctx context.Context, from time.Time) ([]time.Time, error)
	// SaveReferences adds what a file says to the options already known, and
	// returns how many it matched. Options that were not traded get a row
	// without trades. The session counts as imported for the file.
	SaveReferences(ctx context.Context, file ReferenceFile, date time.Time, refs []OptionReference, versions int) (int, error)
	// AssetsOn returns the bars of all assets in a session.
	AssetsOn(ctx context.Context, date time.Time) ([]AssetBar, error)
	// SaveIntraday stores the candles of a session. The session counts as
	// imported only when it is complete.
	SaveIntraday(ctx context.Context, date time.Time, days []IntradayDay, complete bool) error
	// SaveProvisional replaces the candles of today of these assets. It
	// ignores assets that have not been imported.
	SaveProvisional(ctx context.Context, days []IntradayDay) error
	// FileSessionsSince returns the sessions of a file imported from a date on.
	FileSessionsSince(ctx context.Context, file ReferenceFile, from time.Time) ([]time.Time, error)
}

// AssetOrder is the order of a list of assets.
type AssetOrder string

// The orders. All but ByTicker list only the assets of the last session.
const (
	ByTicker   AssetOrder = "ticker"
	ByTurnover AssetOrder = "turnover"
	ByGain     AssetOrder = "gain"
	ByLoss     AssetOrder = "loss"
)

// AssetOrders returns the known orders.
func AssetOrders() []AssetOrder { return []AssetOrder{ByTicker, ByTurnover, ByGain, ByLoss} }

// AssetFilter selects a page of assets.
type AssetFilter struct {
	// Search matches the start of the ticker or a part of the name.
	Search string
	Kind   AssetKind
	// Order is ByTicker when empty.
	Order AssetOrder
	// After is the last ticker of the previous page, in the order by ticker.
	After string
	// Offset is the number of assets before the page, in the other orders.
	Offset int
	Limit  int
}

// Reader finds market data in the active transaction.
type Reader interface {
	// Assets returns the assets with their last bar.
	Assets(ctx context.Context, filter AssetFilter) ([]AssetBar, error)
	// Asset returns the asset with its last bar, or ErrAssetNotFound.
	Asset(ctx context.Context, ticker string) (AssetBar, error)
	// Quote returns nil when there is no delayed quote.
	Quote(ctx context.Context, ticker string) (*DelayedQuote, error)
	// Bars returns the last bars up to a date, oldest first.
	Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]AssetBar, error)
	// IntradayBars returns the candles of the last sessions up to a date,
	// oldest first. A session without official candles has the provisional ones.
	IntradayBars(ctx context.Context, ticker string, to time.Time, sessions int) ([]IntradayBar, error)
	// LastSession returns the newest session with prices of any asset, or
	// the zero time without any.
	LastSession(ctx context.Context) (time.Time, error)
	// Expiries returns the expiries traded in the last session of the asset.
	Expiries(ctx context.Context, ticker string) ([]time.Time, error)
	// Chain returns the options of one expiry in the last session of the
	// asset, ordered by strike.
	Chain(ctx context.Context, ticker string, expiry time.Time) ([]OptionQuote, error)
	// OptionsOn returns all options of an asset in one session.
	OptionsOn(ctx context.Context, ticker string, date time.Time) ([]OptionQuote, error)
	// Option returns the last quote of an option, or ErrOptionNotFound.
	Option(ctx context.Context, ticker string, expiry time.Time) (OptionQuote, error)
}
