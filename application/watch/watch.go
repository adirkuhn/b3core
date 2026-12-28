// Package watch contains the use cases of the watchlists: the shares a user
// follows, and their check after each session.
package watch

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	appmarket "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
)

// SignalSessions is how many sessions of signals a summary shows.
const SignalSessions = 10

// Bars reads the daily bars of a share, oldest first.
type Bars interface {
	Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error)
}

// Signals reads the signals of the scan.
type Signals interface {
	Session(ctx context.Context, date time.Time, tickers []string) ([]chart.Signal, error)
	List(ctx context.Context, f chart.SignalFilter) ([]chart.ListedSignal, int, error)
}

// Ideas reads the ideas made after a session, one for each structure.
type Ideas interface {
	Ideas(ctx context.Context, date time.Time, underlyings []string) ([]strategy.Scenario, error)
}

// Notifications reads the alert rules of a tenant and adds notifications.
type Notifications interface {
	Rules(ctx context.Context) ([]alerts.Rule, error)
	AddNotification(ctx context.Context, tenant uuid.UUID, n alerts.Notification) (bool, error)
}

// Quotes reads the delayed quotes of assets and options by ticker.
type Quotes interface {
	DelayedQuotes(ctx context.Context, tickers []string) (map[string]market.DelayedQuote, error)
}

// Live reads the latest quotes that the Profit of a user sent.
type Live interface {
	Latest(ctx context.Context, user uuid.UUID, tickers []string) (map[string]realtime.Quote, error)
}

// Deps are what the use cases of the watchlists need.
type Deps struct {
	Transactor    application.Transactor
	Items         watch.Repository
	Notifications Notifications
	Bars          Bars
	Signals       Signals
	Ideas         Ideas
	// Quotes reads the delayed quotes of B3, for the check during the session.
	Quotes Quotes
	// Live reads the quotes that the Profit of a user sent.
	Live     Live
	Recorder events.Recorder
	Clock    application.Clock
}

func (d Deps) record(ctx context.Context, build func() (events.Event, error)) error {
	event, err := build()
	if err != nil {
		return err
	}
	return d.Recorder.Record(ctx, event)
}

func ownerOf(user identity.Identity) watch.Owner {
	return watch.Owner{TenantID: user.TenantID, UserID: user.UserID}
}

// IdeaOf is the idea of a scenario as the watchlists read it.
func IdeaOf(s strategy.Scenario) watch.Idea {
	// The net price in units of a ten-thousandth, as the prices of B3.
	return watch.Idea{Structure: s.Structure, Cost: math.Round(s.Legs.Cost()*1e4) / 1e4, Expiry: s.Expiry}
}

// Summary is a watched share with what the last session brought.
type Summary struct {
	watch.Item
	// Last and Before are the last two bars, nil when unknown.
	Last, Before *market.AssetBar
	Signals      []chart.ListedSignal
	// Ideas are the ideas made after the last session, the most likely to
	// profit in theory first.
	Ideas []strategy.Scenario
}

// Watchlist reads and changes the watchlist of a user.
type Watchlist struct{ deps Deps }

// NewWatchlist wires the use case.
func NewWatchlist(deps Deps) *Watchlist { return &Watchlist{deps} }

// List returns the shares of a user with their summaries, by ticker.
func (uc *Watchlist) List(ctx context.Context, user identity.Identity) ([]Summary, error) {
	var out []Summary
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		items, err := uc.deps.Items.List(ctx, user.UserID)
		if err != nil || len(items) == 0 {
			return err
		}
		tickers := make([]string, len(items))
		for i, item := range items {
			tickers[i] = item.Ticker
		}
		today := calendar.Today(uc.deps.Clock.Now())
		latest := today
		if !calendar.IsSession(latest) {
			latest = calendar.PreviousSession(latest)
		}
		since := calendar.SessionsBefore(latest, SignalSessions)
		signals, _, err := uc.deps.Signals.List(ctx, chart.SignalFilter{Since: since, Tickers: tickers, Limit: 10 * len(tickers)})
		if err != nil {
			return err
		}
		out = make([]Summary, len(items))
		byDate := map[time.Time][]string{}
		for i, item := range items {
			out[i].Item = item
			bars, err := uc.deps.Bars.Bars(ctx, item.Ticker, today, 2)
			if err != nil {
				return err
			}
			if n := len(bars); n > 0 {
				out[i].Last = &bars[n-1]
				if n > 1 {
					out[i].Before = &bars[n-2]
				}
				byDate[bars[n-1].Date] = append(byDate[bars[n-1].Date], item.Ticker)
			}
			for _, s := range signals {
				if s.Ticker == item.Ticker {
					out[i].Signals = append(out[i].Signals, s)
				}
			}
		}
		for date, group := range byDate {
			ideas, err := uc.deps.Ideas.Ideas(ctx, date, group)
			if err != nil {
				return err
			}
			for i := range out {
				for _, s := range ideas {
					if s.Underlying == out[i].Ticker {
						out[i].Ideas = append(out[i].Ideas, s)
					}
				}
				slices.SortStableFunc(out[i].Ideas, func(a, b strategy.Scenario) int {
					return compareProb(b, a)
				})
			}
		}
		return nil
	})
	return out, err
}

func compareProb(a, b strategy.Scenario) int {
	pa, pb := 0.0, 0.0
	if a.Idea != nil {
		pa = a.Idea.ProbTheoretical
	}
	if b.Idea != nil {
		pb = b.Idea.ProbTheoretical
	}
	switch {
	case pa < pb:
		return -1
	case pa > pb:
		return 1
	}
	return 0
}

// SaveItemInput adds a share or changes its prices.
type SaveItemInput struct {
	User      identity.Identity
	Ticker    string
	BuyBelow  *float64
	SellAbove *float64
	Origin    events.Origin
}

// Save adds a share, or changes its prices and keeps its entries.
func (uc *Watchlist) Save(ctx context.Context, in SaveItemInput) (watch.Item, error) {
	item, err := watch.NewItem(in.Ticker, in.BuyBelow, in.SellAbove)
	if err != nil {
		return watch.Item{}, err
	}
	var saved watch.Item
	err = uc.deps.Transactor.WithTenant(ctx, in.User.TenantID, func(ctx context.Context) error {
		bars, err := uc.deps.Bars.Bars(ctx, item.Ticker, uc.deps.Clock.Now(), 1)
		if err != nil {
			return err
		}
		if len(bars) == 0 {
			return fmt.Errorf("%w: %s", watch.ErrUnknownAsset, item.Ticker)
		}
		if saved, err = uc.deps.Items.Save(ctx, ownerOf(in.User), item); err != nil {
			return err
		}
		items, err := uc.deps.Items.List(ctx, in.User.UserID)
		if err != nil {
			return err
		}
		for _, i := range items {
			if i.Ticker == saved.Ticker {
				saved.Entries = i.Entries
			}
		}
		return uc.deps.record(ctx, func() (events.Event, error) {
			return events.NewWatchItemSaved(in.User.TenantID, events.WatchPayload{UserID: in.User.UserID, Ticker: item.Ticker}, in.Origin,
				uc.deps.Clock.Now())
		})
	})
	return saved, err
}

// Remove takes a share and its entries off.
func (uc *Watchlist) Remove(ctx context.Context, user identity.Identity, ticker string, origin events.Origin) error {
	return uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		removed, err := uc.deps.Items.Remove(ctx, user.UserID, ticker)
		if err != nil {
			return err
		}
		if !removed {
			return watch.ErrNotFound
		}
		return uc.deps.record(ctx, func() (events.Event, error) {
			return events.NewWatchItemRemoved(user.TenantID, events.WatchPayload{UserID: user.UserID, Ticker: ticker}, origin, uc.deps.Clock.Now())
		})
	})
}

// SaveEntryInput sets the entry of a structure on a watched share.
type SaveEntryInput struct {
	User      identity.Identity
	Ticker    string
	Structure strategy.Structure
	Target    float64
	Origin    events.Origin
}

// SaveEntry sets an entry.
func (uc *Watchlist) SaveEntry(ctx context.Context, in SaveEntryInput) (watch.Entry, error) {
	entry, err := watch.NewEntry(in.Structure, in.Target)
	if err != nil {
		return watch.Entry{}, err
	}
	var saved watch.Entry
	err = uc.deps.Transactor.WithTenant(ctx, in.User.TenantID, func(ctx context.Context) (err error) {
		if saved, err = uc.deps.Items.SaveEntry(ctx, ownerOf(in.User), in.Ticker, entry); err != nil {
			return err
		}
		return uc.deps.record(ctx, func() (events.Event, error) {
			return events.NewWatchEntrySaved(in.User.TenantID, events.WatchPayload{UserID: in.User.UserID, Ticker: in.Ticker,
				Structure: string(in.Structure)}, in.Origin, uc.deps.Clock.Now())
		})
	})
	return saved, err
}

// RemoveEntry stops following a structure.
func (uc *Watchlist) RemoveEntry(ctx context.Context, user identity.Identity, ticker string, s strategy.Structure, origin events.Origin) error {
	return uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		removed, err := uc.deps.Items.RemoveEntry(ctx, user.UserID, ticker, s)
		if err != nil {
			return err
		}
		if !removed {
			return watch.ErrNotFound
		}
		return uc.deps.record(ctx, func() (events.Event, error) {
			return events.NewWatchEntryRemoved(user.TenantID, events.WatchPayload{UserID: user.UserID, Ticker: ticker, Structure: string(s)},
				origin, uc.deps.Clock.Now())
		})
	})
}

// Runs tells the sessions a job has done.
type Runs interface {
	Done(ctx context.Context, job jobs.Name, from time.Time) ([]time.Time, error)
}

// Ready tells the workers that a session can be checked, once the signals
// and the ideas of the session are made. It runs in the ingest process,
// which cannot read the watchlists.
type Ready struct {
	transactor application.Transactor
	runs       Runs
	recorder   events.Recorder
	clock      application.Clock
}

// NewReady wires the use case.
func NewReady(transactor application.Transactor, runs Runs, recorder events.Recorder, clock application.Clock) *Ready {
	return &Ready{transactor, runs, recorder, clock}
}

// Execute records that the session is ready, or returns ErrNotPublished so
// that the run waits for the jobs it needs.
func (uc *Ready) Execute(ctx context.Context, in appmarket.ImportInput) (int, error) {
	return 1, uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		for _, job := range []jobs.Name{jobs.Signals, jobs.Scenarios} {
			done, err := uc.runs.Done(ctx, job, in.Date)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(done, func(d time.Time) bool { return d.Equal(in.Date) }) {
				return fmt.Errorf("%w: %s has not run for %s", market.ErrNotPublished, job, in.Date.Format(time.DateOnly))
			}
		}
		event, err := events.NewSessionAnalysed(settings.SystemTenant, in.Date, in.Origin, uc.clock.Now())
		if err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
}

// Check turns a session into the notifications of the watchlists.
type Check struct{ deps Deps }

// NewCheck wires the use case.
func NewCheck(deps Deps) *Check { return &Check{deps} }

// Execute checks every tenant in a transaction of its own. A notification
// that exists is left alone, so a redelivered session adds nothing. ctx must
// carry no transaction.
func (uc *Check) Execute(ctx context.Context, date time.Time, origin events.Origin) error {
	var tenants []uuid.UUID
	err := uc.deps.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		tenants, err = uc.deps.Items.Tenants(ctx)
		return err
	})
	if err != nil {
		return fmt.Errorf("find tenants: %w", err)
	}
	for _, tenant := range tenants {
		if err := uc.deps.Transactor.WithTenant(ctx, tenant, func(ctx context.Context) error {
			return uc.checkTenant(ctx, tenant, date, origin)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (uc *Check) checkTenant(ctx context.Context, tenant uuid.UUID, date time.Time, origin events.Origin) error {
	all, err := uc.deps.Items.All(ctx)
	if err != nil {
		return err
	}
	rules, err := uc.deps.Notifications.Rules(ctx)
	if err != nil {
		return err
	}
	byUser := map[uuid.UUID]alerts.Rule{}
	for _, r := range rules {
		byUser[r.UserID] = r
	}
	sessions, err := uc.sessions(ctx, date, all)
	if err != nil {
		return err
	}
	now := uc.deps.Clock.Now()
	added := 0
	for user, items := range all {
		rule, ok := byUser[user]
		if !ok {
			rule = alerts.DefaultRule
		}
		for _, item := range items {
			for _, n := range watch.Check(item, rule, sessions[item.Ticker]) {
				n.ID, n.UserID, n.CreatedAt = uuid.Must(uuid.NewV7()), user, now
				ok, err := uc.deps.Notifications.AddNotification(ctx, tenant, n)
				if err != nil {
					return err
				}
				if !ok {
					continue
				}
				added++
				if rule.Telegram {
					if err := uc.deps.record(ctx, func() (events.Event, error) {
						return events.NewNotificationCreated(tenant, n.ID, user, origin, now)
					}); err != nil {
						return err
					}
				}
			}
		}
	}
	return uc.deps.record(ctx, func() (events.Event, error) { return events.NewWatchChecked(tenant, date, added, origin, now) })
}

// sessions reads what the session and the one before brought for every
// watched share.
func (uc *Check) sessions(ctx context.Context, date time.Time, all map[uuid.UUID][]watch.Item) (map[string]watch.Session, error) {
	var tickers []string
	for _, items := range all {
		for _, i := range items {
			if !slices.Contains(tickers, i.Ticker) {
				tickers = append(tickers, i.Ticker)
			}
		}
	}
	slices.Sort(tickers)
	previous := calendar.PreviousSession(date)
	signals, err := uc.deps.Signals.Session(ctx, date, tickers)
	if err != nil {
		return nil, err
	}
	ideas, err := uc.deps.Ideas.Ideas(ctx, date, tickers)
	if err != nil {
		return nil, err
	}
	earlier, err := uc.deps.Ideas.Ideas(ctx, previous, tickers)
	if err != nil {
		return nil, err
	}
	out := make(map[string]watch.Session, len(tickers))
	for _, ticker := range tickers {
		s := watch.Session{Date: date, Previous: previous}
		bars, err := uc.deps.Bars.Bars(ctx, ticker, date, 2)
		if err != nil {
			return nil, err
		}
		if n := len(bars); n > 0 && bars[n-1].Date.Equal(date) {
			s.Bar = &bars[n-1].Bar
			if n > 1 {
				s.Before = &bars[n-2].Bar
			}
		}
		for _, signal := range signals {
			if signal.Ticker == ticker {
				s.Signals = append(s.Signals, signal)
			}
		}
		for _, i := range ideas {
			if i.Underlying == ticker {
				s.Ideas = append(s.Ideas, IdeaOf(i))
			}
		}
		for _, i := range earlier {
			if i.Underlying == ticker {
				s.Earlier = append(s.Earlier, IdeaOf(i))
			}
		}
		out[ticker] = s
	}
	return out, nil
}
