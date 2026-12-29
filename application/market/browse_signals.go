package market

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/watch"
)

// SignalSessions is how many sessions back the list of signals reaches: the
// sessions whose setups the latest one can still confirm.
const SignalSessions = 10

// Watchlist reads the shares a user watches.
type Watchlist interface {
	List(ctx context.Context, user uuid.UUID) ([]watch.Item, error)
}

// BrowseSignals lists the signals of the recent scans. They belong to no
// tenant, so the caller only has to be logged in; the shares the caller
// watches come first.
type BrowseSignals struct {
	transactor application.Transactor
	signals    chart.Signals
	settings   settings.Repository
	watchlist  Watchlist
	clock      application.Clock
}

// NewBrowseSignals wires the use case.
func NewBrowseSignals(transactor application.Transactor, signals chart.Signals, settings settings.Repository, watchlist Watchlist,
	clock application.Clock) *BrowseSignals {
	return &BrowseSignals{transactor, signals, settings, watchlist, clock}
}

// List returns a page of the signals of the last sessions of the stocks
// most traded, as many as an admin sets, and of those the user watches,
// which come first; then newest first.
func (uc *BrowseSignals) List(ctx context.Context, user identity.Identity, f chart.SignalFilter) ([]chart.ListedSignal, int, error) {
	today := calendar.Today(uc.clock.Now())
	if !calendar.IsSession(today) {
		today = calendar.PreviousSession(today)
	}
	f.Since = calendar.SessionsBefore(today, SignalSessions)
	if err := uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		items, err := uc.watchlist.List(ctx, user.UserID)
		for _, i := range items {
			f.First = append(f.First, i.Ticker)
		}
		return err
	}); err != nil {
		return nil, 0, err
	}
	slices.Sort(f.First)
	var found []chart.ListedSignal
	var total int
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		values, err := uc.settings.All(ctx)
		if err != nil {
			return err
		}
		f.Top = settings.Values(values).SignalsTopShares()
		found, total, err = uc.signals.List(ctx, f)
		return err
	})
	return found, total, err
}
