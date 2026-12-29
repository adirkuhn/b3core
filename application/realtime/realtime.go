// Package realtime contains the use cases of the 5-minute bars that the
// MetaTrader 5 of a user sends: store them, tell the prices of the watchlist
// they reach, and read them back.
package realtime

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/watch"
)

// MaxBrowse is the most bars a read returns: two days of bars.
const MaxBrowse = int(realtime.Window / realtime.Interval)

// Watchlist reads the shares a user watches.
type Watchlist interface {
	List(ctx context.Context, user uuid.UUID) ([]watch.Item, error)
}

// Alerts reads the rule of a user and adds notifications.
type Alerts interface {
	Rule(ctx context.Context, user uuid.UUID) (alerts.Rule, error)
	AddNotification(ctx context.Context, tenant uuid.UUID, n alerts.Notification) (bool, error)
}

// Daily reads the daily bars of a share, oldest first.
type Daily interface {
	Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error)
}

// Deps are what the use cases need.
type Deps struct {
	Transactor application.Transactor
	Bars       realtime.Repository
	Watchlist  Watchlist
	Alerts     Alerts
	Daily      Daily
	Settings   settings.Repository
	Recorder   events.Recorder
	Clock      application.Clock
	// Sink stores the quotes that the Profit of a user sends, and Quotes
	// reads them back.
	Sink   realtime.QuoteSink
	Quotes realtime.Quotes
	// Trades, Ideas and Chains tell which options a collector follows.
	Trades Trades
	Ideas  Ideas
	Chains Chains
	// Listed tells the options that exist, so that a push stores no other.
	Listed Listed
	// Rates gives the Selic of a day, to price options.
	Rates Rates
	// Focus keeps the shares a user has open in the page.
	Focus realtime.FocusStore
	// LiveLegs gives the legs of the ideas built at the prices of Profit.
	LiveLegs LiveLegs
}

// LiveLegs gives the tickers of the legs of the ideas a user built for a
// share at the prices of Profit since a time, so that the focus follows them.
type LiveLegs interface {
	Legs(user uuid.UUID, ticker string, since time.Time) []string
}

// PushInput is a push of bars by an API key of the realtime kind.
type PushInput struct {
	User   identity.Identity
	KeyID  uuid.UUID
	Bars   []realtime.Bar
	Origin events.Origin
}

// Pushed counts what a push kept.
type Pushed struct {
	Stored, Ignored, Notifications int
}

// Push stores the bars of the shares on the watchlist of the user and tells
// the prices to buy and to sell that the session has reached.
type Push struct{ deps Deps }

// NewPush wires the use case.
func NewPush(deps Deps) *Push { return &Push{deps} }

// Execute returns realtime.ErrInvalid for a push that breaks a limit.
func (uc *Push) Execute(ctx context.Context, in PushInput) (Pushed, error) {
	now := uc.deps.Clock.Now()
	if err := realtime.Check(in.Bars, now); err != nil {
		return Pushed{}, err
	}
	var retention time.Duration
	if err := uc.deps.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.deps.Settings.All(ctx)
		retention = settings.Values(values).RealtimeRetention()
		return err
	}); err != nil {
		return Pushed{}, err
	}
	var out Pushed
	err := uc.deps.Transactor.WithTenant(ctx, in.User.TenantID, func(ctx context.Context) error {
		items, err := uc.deps.Watchlist.List(ctx, in.User.UserID)
		if err != nil {
			return err
		}
		watched := map[string]watch.Item{}
		for _, i := range items {
			watched[i.Ticker] = i
		}
		var keep []realtime.Bar
		for _, b := range in.Bars {
			if _, ok := watched[b.Ticker]; ok {
				keep = append(keep, b)
			}
		}
		out.Stored, out.Ignored = len(keep), len(in.Bars)-len(keep)
		if len(keep) > 0 {
			if err := uc.deps.Bars.Save(ctx, in.User.TenantID, in.User.UserID, keep, now); err != nil {
				return err
			}
		}
		if err := uc.deps.Bars.Prune(ctx, in.User.UserID, now.Add(-retention)); err != nil {
			return err
		}
		if out.Notifications, err = uc.levels(ctx, in, keep, watched, now); err != nil {
			return err
		}
		latest := time.Time{}
		for _, b := range keep {
			if b.At.After(latest) {
				latest = b.At
			}
		}
		payload := events.RealtimeBarsPayload{UserID: in.User.UserID, KeyID: in.KeyID, Bars: out.Stored, Ignored: out.Ignored,
			Notifications: out.Notifications}
		if !latest.IsZero() {
			payload.Latest = latest.UTC().Format(time.RFC3339)
		}
		event, err := events.NewRealtimeBarsReceived(in.User.TenantID, payload, in.Origin, now)
		if err != nil {
			return err
		}
		return uc.deps.Recorder.Record(ctx, event)
	})
	return out, err
}

// levels checks the prices of the watchlist against the session so far, the
// same way the check after the session does, so that each is told once a day.
func (uc *Push) levels(ctx context.Context, in PushInput, keep []realtime.Bar, watched map[string]watch.Item, now time.Time) (int, error) {
	rule, err := uc.deps.Alerts.Rule(ctx, in.User.UserID)
	if errors.Is(err, alerts.ErrNoRule) {
		rule, err = alerts.DefaultRule, nil
	}
	if err != nil || !rule.WatchLevels {
		return 0, err
	}
	today := calendar.Today(now)
	// A day without a session has no prices to tell, whatever a terminal sends.
	if !calendar.IsSession(today) {
		return 0, nil
	}
	var tickers []string
	for _, b := range keep {
		if calendar.Today(b.At).Equal(today) && !slices.Contains(tickers, b.Ticker) {
			tickers = append(tickers, b.Ticker)
		}
	}
	slices.Sort(tickers)
	added := 0
	for _, ticker := range tickers {
		item := watched[ticker]
		if item.BuyBelow == nil && item.SellAbove == nil {
			continue
		}
		bars, err := uc.deps.Bars.Since(ctx, in.User.UserID, ticker, calendar.At(today, 0), realtime.MaxSessionBars)
		if err != nil {
			return 0, err
		}
		day, ok := realtime.Day(bars, ticker, today)
		if !ok {
			continue
		}
		session := watch.Session{Date: today, Bar: &day, Previous: calendar.PreviousSession(today)}
		daily, err := uc.deps.Daily.Bars(ctx, ticker, calendar.PreviousSession(today), 1)
		if err != nil {
			return 0, err
		}
		if n := len(daily); n > 0 && daily[n-1].Date.Equal(session.Previous) {
			session.Before = &daily[n-1].Bar
		}
		item.Entries = nil // entries are priced from the quotes of options
		quoted := bars[len(bars)-1].At
		for _, n := range watch.Check(item, alerts.Rule{RuleInput: alerts.RuleInput{WatchLevels: true}}, session) {
			n.ID, n.UserID, n.CreatedAt = uuid.Must(uuid.NewV7()), in.User.UserID, now
			n.Source, n.QuotedAt = alerts.MT5, &quoted
			ok, err := uc.deps.Alerts.AddNotification(ctx, in.User.TenantID, n)
			if err != nil {
				return 0, err
			}
			if !ok {
				continue
			}
			added++
			if rule.Telegram {
				event, err := events.NewNotificationCreated(in.User.TenantID, n.ID, in.User.UserID, in.Origin, now)
				if err != nil {
					return 0, err
				}
				if err := uc.deps.Recorder.Record(ctx, event); err != nil {
					return 0, err
				}
			}
		}
	}
	return added, nil
}

// Browse reads the bars of a share that a user sent in the last two days.
type Browse struct{ deps Deps }

// NewBrowse wires the use case.
func NewBrowse(deps Deps) *Browse { return &Browse{deps} }

// Execute returns the bars oldest first.
func (uc *Browse) Execute(ctx context.Context, user identity.Identity, ticker string) ([]realtime.Bar, error) {
	var out []realtime.Bar
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		out, err = uc.deps.Bars.Since(ctx, user.UserID, ticker, uc.deps.Clock.Now().Add(-realtime.Window), MaxBrowse)
		return err
	})
	return out, err
}
