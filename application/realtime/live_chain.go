package realtime

import (
	"context"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/realtime"
)

// MaxLiveChain is the most options a live chain returns.
const MaxLiveChain = 400

// Rates gives the Selic rate of a day.
type Rates interface {
	RateOn(ctx context.Context, date time.Time) (market.Rate, error)
}

// LiveOption is an option of the chain valued with the quote of Profit.
type LiveOption struct {
	Ticker   string
	QuotedAt time.Time
	realtime.Valued
}

// LiveChainOutput is an expiry of a share valued at the live spot.
type LiveChainOutput struct {
	Spot     float64
	QuotedAt time.Time
	Expiry   time.Time
	Items    []LiveOption
}

// LiveChain values, at the last price of Profit of a share, the options of
// one of its expiries that Profit sent lately.
type LiveChain struct{ deps Deps }

// NewLiveChain wires the use case.
func NewLiveChain(deps Deps) *LiveChain { return &LiveChain{deps} }

// Execute takes the nearest expiry when none is given. It returns
// realtime.ErrInvalid for a ticker that is not a share or an expiry it has
// no options in, and realtime.ErrNoLiveQuote when the share has no fresh
// last price.
func (uc *LiveChain) Execute(ctx context.Context, user identity.Identity, share string, expiry *time.Time) (LiveChainOutput, error) {
	if !realtime.IsTicker(share) || realtime.IsOption(share) {
		return LiveChainOutput{}, realtime.ErrInvalid
	}
	now := uc.deps.Clock.Now()
	var out LiveChainOutput
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		family, err := uc.deps.Quotes.Family(ctx, user.UserID, share[:4], now.Add(-realtime.MaxFresh), realtime.MaxStored)
		if err != nil {
			return err
		}
		quotes := make(map[string]realtime.Quote, len(family))
		for _, q := range family {
			quotes[q.Ticker] = q
		}
		spot, ok := quotes[share]
		if !ok || spot.Last == nil || !spot.Fresh(now) {
			return realtime.ErrNoLiveQuote
		}
		expiries, err := uc.deps.Chains.Expiries(ctx, share)
		if err != nil {
			return err
		}
		chosen, ok := pick(expiries, expiry)
		if !ok {
			return realtime.ErrInvalid
		}
		chain, err := uc.deps.Chains.Chain(ctx, share, chosen)
		if err != nil {
			return err
		}
		rate, err := uc.deps.Rates.RateOn(ctx, calendar.Today(now))
		if err != nil {
			return err
		}
		out = LiveChainOutput{Spot: *spot.Last, QuotedAt: spot.QuotedAt, Expiry: chosen}
		for _, o := range chain {
			q, sent := quotes[o.Ticker]
			if !sent || len(out.Items) == MaxLiveChain {
				continue
			}
			if v, ok := realtime.Value(o, q, *spot.Last, rate.Selic, now); ok {
				out.Items = append(out.Items, LiveOption{Ticker: o.Ticker, QuotedAt: q.QuotedAt, Valued: v})
			}
		}
		return nil
	})
	return out, err
}

// pick returns the expiry asked, if the share has it, or the nearest.
func pick(expiries []time.Time, asked *time.Time) (time.Time, bool) {
	if len(expiries) == 0 {
		return time.Time{}, false
	}
	if asked == nil {
		return slices.MinFunc(expiries, func(a, b time.Time) int { return a.Compare(b) }), true
	}
	i := slices.IndexFunc(expiries, func(e time.Time) bool { return e.Equal(*asked) })
	return expiries[max(i, 0)], i >= 0
}
