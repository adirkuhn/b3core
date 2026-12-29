package realtime

import (
	"context"
	"slices"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/realtime"
)

// Focus keeps the shares a user has open in the page, which the collector
// follows every few seconds with their chain.
type Focus struct{ deps Deps }

// NewFocus wires the use case.
func NewFocus(deps Deps) *Focus { return &Focus{deps} }

// Mark puts a share in focus for realtime.FocusFor. A user has at most
// realtime.MaxFocus shares in focus: a new one takes the place of the one
// that ends first. It returns realtime.ErrInvalid for a ticker that is not a
// share. The focus records no event: it is the presence of an open page.
func (uc *Focus) Mark(ctx context.Context, user identity.Identity, ticker string) error {
	if !realtime.IsTicker(ticker) || realtime.IsOption(ticker) {
		return realtime.ErrInvalid
	}
	now := uc.deps.Clock.Now()
	return uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		if err := uc.deps.Focus.Mark(ctx, user.TenantID, user.UserID, ticker, now.Add(realtime.FocusFor)); err != nil {
			return err
		}
		active, err := uc.deps.Focus.Active(ctx, user.UserID, now)
		if err != nil {
			return err
		}
		var drop []string
		for _, f := range active[:max(0, len(active)-realtime.MaxFocus)] {
			if f.Ticker != ticker {
				drop = append(drop, f.Ticker)
			}
		}
		return uc.deps.Focus.Remove(ctx, user.UserID, drop, now)
	})
}

// Read returns the shares in focus now and, for each, the options of the
// legs of its ideas at the prices of Profit, kept for realtime.KeepIdeas,
// then those up to realtime.Horizon within realtime.FocusRange of the spot
// of the last session, nearest expiry and strike first, at most
// realtime.MaxFocusOptions in all.
func (uc *Focus) Read(ctx context.Context, user identity.Identity) (Followed, error) {
	now := uc.deps.Clock.Now()
	var out Followed
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		active, err := uc.deps.Focus.Active(ctx, user.UserID, now)
		if err != nil {
			return err
		}
		for _, f := range active[:min(len(active), realtime.MaxFocus)] {
			out.Shares = append(out.Shares, f.Ticker)
		}
		slices.Sort(out.Shares)
		for _, share := range out.Shares {
			chains, err := chainsAhead(ctx, uc.deps.Chains, share, calendar.Today(now))
			if err != nil {
				return err
			}
			var all []market.OptionQuote
			spot := 0.0
			for _, chain := range chains {
				for _, o := range chain {
					if spot == 0 && o.Spot > 0 {
						spot = o.Spot
					}
				}
				all = append(all, chain...)
			}
			room := realtime.MaxFocusOptions / len(out.Shares)
			var legs []string
			if uc.deps.LiveLegs != nil {
				legs = uc.deps.LiveLegs.Legs(user.UserID, share, now.Add(-realtime.KeepIdeas))
			}
			out.Options = append(out.Options, legsFirst(legs, realtime.FocusOptions(all, spot, room), room)...)
		}
		return nil
	})
	return out, err
}

// legsFirst returns the options of the legs and then the others, once each
// and at most room of them.
func legsFirst(legs, others []string, room int) []string {
	seen := map[string]bool{}
	out := make([]string, 0, room)
	for _, t := range slices.Concat(legs, others) {
		if len(out) == room {
			break
		}
		if realtime.IsOption(t) && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}
