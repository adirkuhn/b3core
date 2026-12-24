package market

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/settings"
)

// SignalSessions is how many sessions back the list of signals reaches: the
// sessions whose setups the latest one can still confirm.
const SignalSessions = 10

// BrowseSignals lists the signals of the recent scans. They belong to no
// tenant, so the caller only has to be logged in.
type BrowseSignals struct {
	transactor application.Transactor
	signals    chart.Signals
	clock      application.Clock
}

// NewBrowseSignals wires the use case.
func NewBrowseSignals(transactor application.Transactor, signals chart.Signals, clock application.Clock) *BrowseSignals {
	return &BrowseSignals{transactor, signals, clock}
}

// List returns a page of the signals of the last sessions, newest first.
func (uc *BrowseSignals) List(ctx context.Context, f chart.SignalFilter) ([]chart.ListedSignal, int, error) {
	today := calendar.Today(uc.clock.Now())
	if !calendar.IsSession(today) {
		today = calendar.PreviousSession(today)
	}
	f.Since = calendar.SessionsBefore(today, SignalSessions)
	var found []chart.ListedSignal
	var total int
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		found, total, err = uc.signals.List(ctx, f)
		return err
	})
	return found, total, err
}
