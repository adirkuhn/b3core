package journal

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// Notifications reads the alert rules of a tenant, adds notifications and
// tells whether one was added for a trade.
type Notifications interface {
	Rules(ctx context.Context) ([]alerts.Rule, error)
	AddNotification(ctx context.Context, tenant uuid.UUID, n alerts.Notification) (bool, error)
	// Told reports a notification of the kind for the trade, and the leg
	// when not empty, created since the time.
	Told(ctx context.Context, trade uuid.UUID, kind alerts.Kind, leg string, since time.Time) (bool, error)
}

// Bars reads the daily bars of a share, oldest first.
type Bars interface {
	Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error)
}

// Rates reads the Selic of a session.
type Rates interface {
	RateOn(ctx context.Context, date time.Time) (market.Rate, error)
}

// CheckDeps are what the check of the journal needs.
type CheckDeps struct {
	Transactor    application.Transactor
	Trades        journal.OpenTrades
	Notifications Notifications
	Bars          Bars
	Marks         Marks
	Rates         Rates
	Settings      settings.Repository
	Recorder      events.Recorder
	Clock         application.Clock
}

// Check turns a session into the notifications of the open trades: their
// stop, target and point to manage, the options due to roll and the steps of
// a mesh of fences.
type Check struct{ deps CheckDeps }

// NewCheck wires the use case.
func NewCheck(deps CheckDeps) *Check { return &Check{deps} }

// Execute checks every tenant in a transaction of its own. ctx must carry no
// transaction.
func (uc *Check) Execute(ctx context.Context, date time.Time, origin events.Origin) error {
	var (
		tenants []uuid.UUID
		rules   journal.CheckRules
		selic   float64
	)
	err := uc.deps.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.deps.Settings.All(ctx)
		if err != nil {
			return err
		}
		rules = settings.Values(values).Checks()
		rate, err := uc.deps.Rates.RateOn(ctx, date)
		if err != nil {
			return err
		}
		selic = rate.Selic
		tenants, err = uc.deps.Trades.Tenants(ctx)
		return err
	})
	if err != nil {
		return fmt.Errorf("prepare the check of the journal: %w", err)
	}
	for _, tenant := range tenants {
		if err := uc.deps.Transactor.WithTenant(ctx, tenant, func(ctx context.Context) error {
			return uc.checkTenant(ctx, tenant, date, rules, selic, origin)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (uc *Check) checkTenant(ctx context.Context, tenant uuid.UUID, date time.Time, rules journal.CheckRules, selic float64,
	origin events.Origin) error {
	trades, err := uc.deps.Trades.Open(ctx)
	if err != nil {
		return err
	}
	byUser, err := uc.rules(ctx)
	if err != nil {
		return err
	}
	var contracts []journal.Contract
	for _, t := range trades {
		contracts = append(contracts, t.Contracts()...)
	}
	marks, err := uc.deps.Marks.LastCloses(ctx, contracts)
	if err != nil {
		return err
	}
	sessions := map[string]*journal.Session{}
	var found []alerts.Notification
	meshes := map[string][]journal.Lot{} // by user and share
	for _, t := range trades {
		if !byUser(t.UserID).Journal {
			continue
		}
		s, err := uc.session(ctx, sessions, t.Underlying, date, marks, selic)
		if err != nil {
			return err
		}
		if s == nil {
			continue
		}
		var failed error
		told := func(kind alerts.Kind, leg string) bool {
			since := t.CreatedAt
			if t.Plan != nil && leg == "" {
				since = t.Plan.UpdatedAt
			}
			ok, err := uc.deps.Notifications.Told(ctx, t.ID, kind, leg, since)
			if err != nil {
				failed = err
			}
			return ok || err != nil
		}
		found = append(found, t.Check(*s, rules, told)...)
		if failed != nil {
			return failed
		}
		if journal.Fences(t.Structure) {
			reference, err := uc.closeOn(ctx, t.Underlying, t.OpenedOn)
			if err != nil {
				return err
			}
			if reference > 0 {
				key := t.UserID.String() + "/" + t.Underlying
				meshes[key] = append(meshes[key], journal.Lot{Trade: t, Reference: reference})
			}
		}
	}
	keys := make([]string, 0, len(meshes))
	for k := range meshes {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		lots := meshes[k]
		found = append(found, journal.Mesh(lots, *sessions[lots[0].Underlying], rules)...)
	}
	return uc.add(ctx, tenant, date, found, byUser, origin)
}

func (uc *Check) rules(ctx context.Context) (func(uuid.UUID) alerts.Rule, error) {
	rules, err := uc.deps.Notifications.Rules(ctx)
	if err != nil {
		return nil, err
	}
	byUser := map[uuid.UUID]alerts.Rule{}
	for _, r := range rules {
		byUser[r.UserID] = r
	}
	return func(user uuid.UUID) alerts.Rule {
		if r, ok := byUser[user]; ok {
			return r
		}
		return alerts.DefaultRule
	}, nil
}

// session reads the session of a share once, or nil when it has no bar of
// the date.
func (uc *Check) session(ctx context.Context, cache map[string]*journal.Session, ticker string, date time.Time,
	marks map[journal.Contract]journal.Mark, selic float64) (*journal.Session, error) {
	if s, ok := cache[ticker]; ok {
		return s, nil
	}
	bars, err := uc.deps.Bars.Bars(ctx, ticker, date, 2)
	if err != nil {
		return nil, err
	}
	var s *journal.Session
	if n := len(bars); n > 0 && bars[n-1].Date.Equal(date) {
		s = &journal.Session{Date: date, Bar: bars[n-1].Bar, Marks: marks, Selic: selic}
		if n > 1 {
			s.Before = &bars[n-2].Bar
		}
	}
	cache[ticker] = s
	return s, nil
}

// closeOn is the close of a share on a day, or 0 without one.
func (uc *Check) closeOn(ctx context.Context, ticker string, day time.Time) (float64, error) {
	bars, err := uc.deps.Bars.Bars(ctx, ticker, day, 1)
	if err != nil || len(bars) == 0 {
		return 0, err
	}
	return bars[len(bars)-1].Close, nil
}

func (uc *Check) add(ctx context.Context, tenant uuid.UUID, date time.Time, found []alerts.Notification, rule func(uuid.UUID) alerts.Rule,
	origin events.Origin) error {
	now := uc.deps.Clock.Now()
	added := 0
	for _, n := range found {
		n.ID, n.CreatedAt = uuid.Must(uuid.NewV7()), now
		ok, err := uc.deps.Notifications.AddNotification(ctx, tenant, n)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		added++
		if rule(n.UserID).Telegram {
			event, err := events.NewNotificationCreated(tenant, n.ID, n.UserID, origin, now)
			if err != nil {
				return err
			}
			if err := uc.deps.Recorder.Record(ctx, event); err != nil {
				return err
			}
		}
	}
	event, err := events.NewJournalChecked(tenant, date, added, origin, now)
	if err != nil {
		return err
	}
	return uc.deps.Recorder.Record(ctx, event)
}
