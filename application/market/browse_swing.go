package market

import (
	"context"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/swing"
)

// SwingItem is a share of the list, with its surest idea or why it has none.
type SwingItem struct {
	Ticker string
	swing.Share
	Close   float64
	Idea    *swing.Idea
	Missing *swing.Missing
}

// SwingList is what the last scan says to a user.
type SwingList struct {
	// Session is zero before the first scan.
	Session time.Time
	// Watched are the shares the user watches, and MostTraded the others.
	Watched, MostTraded []SwingItem
}

// BrowseSwing lists the ideas of swing trades. They belong to no tenant; the
// watchlist of the caller is read in its own tenant.
type BrowseSwing struct {
	transactor application.Transactor
	readings   swing.Readings
	settings   settings.Repository
	watchlist  Watchlist
}

// NewBrowseSwing wires the use case.
func NewBrowseSwing(transactor application.Transactor, readings swing.Readings, settings settings.Repository, watchlist Watchlist) *BrowseSwing {
	return &BrowseSwing{transactor, readings, settings, watchlist}
}

// List returns every share the user watches and, of the most traded stocks,
// those with an idea, the surest first in each. A filter leaves only ideas.
func (uc *BrowseSwing) List(ctx context.Context, user identity.Identity, f swing.Filter) (SwingList, error) {
	watched := []string{}
	if err := uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		items, err := uc.watchlist.List(ctx, user.UserID)
		for _, i := range items {
			watched = append(watched, i.Ticker)
		}
		return err
	}); err != nil {
		return SwingList{}, err
	}
	slices.Sort(watched)
	var found []swing.Listed
	if err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.settings.All(ctx)
		if err != nil {
			return err
		}
		found, err = uc.readings.List(ctx, watched, settings.Values(values).SignalsTopShares())
		return err
	}); err != nil {
		return SwingList{}, err
	}
	var list SwingList
	read := map[string]bool{}
	for _, l := range found {
		list.Session = l.Session
		read[l.Ticker] = true
		item := SwingItem{Ticker: l.Ticker, Share: l.Share, Close: l.Close, Idea: l.Best(f), Missing: l.Missing}
		mine := slices.Contains(watched, l.Ticker)
		switch {
		case item.Idea == nil && (!mine || f != swing.Filter{}):
		case mine:
			list.Watched = append(list.Watched, item)
		default:
			list.MostTraded = append(list.MostTraded, item)
		}
	}
	if !list.Session.IsZero() && f == (swing.Filter{}) {
		for _, ticker := range watched {
			if !read[ticker] {
				list.Watched = append(list.Watched, SwingItem{Ticker: ticker, Missing: &swing.Missing{Cause: swing.NotRead}})
			}
		}
	}
	surest := func(a, b SwingItem) int { return swing.Compare(a.Idea, b.Idea) }
	slices.SortStableFunc(list.Watched, surest)
	slices.SortStableFunc(list.MostTraded, surest)
	return list, nil
}
