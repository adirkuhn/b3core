package realtime

import (
	"time"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// LiveOptions returns the options of a session as the engine sees them
// during the next one: every option at the live spot, and those Profit sent
// at the mid of their book, with its bid, ask, volatility and Greeks. The
// options given are not changed.
func LiveOptions(options []market.OptionQuote, quotes map[string]Quote, spot, selic float64, now time.Time) []market.OptionQuote {
	out := make([]market.OptionQuote, len(options))
	for i, o := range options {
		o.Spot = spot
		if q, sent := quotes[o.Ticker]; sent && q.Fresh(now) {
			if v, ok := Value(o, q, spot, selic, now); ok {
				o.Close = v.Mid
				o.Valuation = &market.Valuation{Volatility: v.Volatility, Greeks: v.Greeks}
			}
			if q.Bid != nil {
				o.Bid = new(*q.Bid)
			}
			if q.Ask != nil {
				o.Ask = new(*q.Ask)
			}
		}
		out[i] = o
	}
	return out
}

// LegPrice tells where the price of a leg came from.
type LegPrice struct {
	Ticker string
	// Live is true for a price of Profit, false for the close kept.
	Live     bool
	QuotedAt time.Time
}

// Reprice prices the legs of a position at the book of Profit: an option
// bought at the ask, one sold at the bid, and a share at the live spot.
// Legs with no live price keep theirs. The position given is not changed.
func Reprice(legs strategy.Position, quotes map[string]Quote, spot float64, now time.Time) (strategy.Position, []LegPrice) {
	out := append(strategy.Position{}, legs...)
	priced := make([]LegPrice, len(legs))
	for i, l := range out {
		priced[i] = LegPrice{Ticker: l.Ticker}
		if l.Instrument == strategy.Stock {
			out[i].Price, priced[i].Live, priced[i].QuotedAt = spot, true, quotes[l.Ticker].QuotedAt
			continue
		}
		q, sent := quotes[l.Ticker]
		if !sent || !q.Fresh(now) {
			continue
		}
		if price, ok := q.PriceFor(l.Side == strategy.Buy, now); ok {
			out[i].Price, priced[i].Live, priced[i].QuotedAt = price, true, q.QuotedAt
		}
	}
	return out, priced
}
