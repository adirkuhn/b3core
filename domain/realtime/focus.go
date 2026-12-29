package realtime

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/market"
)

// Limits of the focus: the shares a user has open in the page, which the
// collector follows every few seconds with their chain.
const (
	// MaxFocus is how many shares a user has in focus at once.
	MaxFocus = 3
	// FocusFor is how long a mark of the page keeps a share in focus.
	FocusFor = 90 * time.Second
	// MaxFocusOptions is how many options of the shares in focus a collector
	// follows in all.
	MaxFocusOptions = 400
	// FocusRange is how far from the spot, as a share of it, the strikes of
	// the focus go.
	FocusRange = 0.2
	// Horizon is how far ahead the expiries a collector follows go: eight
	// weeks.
	Horizon = 56 * 24 * time.Hour
	// KeepIdeas is how long the ideas built at the prices of Profit are kept,
	// priced again, and their legs followed in the focus.
	KeepIdeas = 10 * time.Minute
)

// FocusOptions picks, from the options of a share, at most limit whose
// strike is within FocusRange of the spot: the nearest expiry first and,
// within it, the strike nearest the spot.
func FocusOptions(chain []market.OptionQuote, spot float64, limit int) []string {
	if !(spot > 0) || limit <= 0 {
		return nil
	}
	var in []market.OptionQuote
	for _, o := range chain {
		if IsOption(o.Ticker) && math.Abs(o.Strike-spot) <= FocusRange*spot+1e-9 {
			in = append(in, o)
		}
	}
	slices.SortFunc(in, func(a, b market.OptionQuote) int {
		return cmp.Or(a.Expiry.Compare(b.Expiry), cmp.Compare(math.Abs(a.Strike-spot), math.Abs(b.Strike-spot)),
			cmp.Compare(a.Strike, b.Strike), cmp.Compare(a.Ticker, b.Ticker))
	})
	out := make([]string, 0, min(limit, len(in)))
	for _, o := range in[:min(limit, len(in))] {
		out = append(out, o.Ticker)
	}
	return out
}

// Focus is a share a user has open in the page, until a time.
type Focus struct {
	Ticker string
	Until  time.Time
}

// FocusStore keeps the focus of each user in the transaction of a tenant.
type FocusStore interface {
	// Mark puts a share in focus until a time, or moves its time on.
	Mark(ctx context.Context, tenant, user uuid.UUID, ticker string, until time.Time) error
	// Active returns the shares in focus at a time, the one that ends first
	// first, at most MaxFocus+1 of them.
	Active(ctx context.Context, user uuid.UUID, at time.Time) ([]Focus, error)
	// Remove takes some shares out of focus, and every share whose focus
	// ended before a time.
	Remove(ctx context.Context, user uuid.UUID, tickers []string, before time.Time) error
}

// Fit takes, in order of ticker and once each, the legs and then the monthly
// options expiry by expiry, nearest first, while they fit in room: past it the
// farthest expiries go first, and then the end of the one that did not fit.
func Fit(legs []string, monthly [][]string, room int) []string {
	seen := map[string]bool{}
	var out []string
	add := func(tickers []string) {
		for _, t := range tickers {
			if len(out) == room {
				return
			}
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	sorted := slices.Clone(legs)
	slices.Sort(sorted)
	add(sorted)
	for _, expiry := range monthly {
		add(expiry)
	}
	slices.Sort(out)
	return out
}
