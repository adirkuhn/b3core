package watch

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
)

// CheckLive prices, during the session, the watchlist of a user from the
// quotes that the user's Profit sent: the prices to buy and to sell of each
// share, and the entries of the ideas of the last session. Only quotes of the
// last fifteen minutes count, and an idea counts only when every leg has
// one. Each is told once a day, whichever check sees it first.
type CheckLive struct{ deps Deps }

// NewCheckLive wires the use case.
func NewCheckLive(deps Deps) *CheckLive { return &CheckLive{deps} }

// Execute checks the watchlist of a user in a transaction of the tenant.
// ctx must carry no transaction.
func (uc *CheckLive) Execute(ctx context.Context, tenant, user uuid.UUID, origin events.Origin) error {
	now := uc.deps.Clock.Now()
	today := calendar.Today(now)
	if !calendar.IsSession(today) {
		return nil
	}
	return uc.deps.Transactor.WithTenant(ctx, tenant, func(ctx context.Context) error {
		items, err := uc.deps.Items.List(ctx, user)
		if err != nil || len(items) == 0 {
			return err
		}
		previous := calendar.PreviousSession(today)
		var underlyings []string
		for _, i := range items {
			if len(i.Entries) > 0 {
				underlyings = append(underlyings, i.Ticker)
			}
		}
		var scenarios []strategy.Scenario
		if len(underlyings) > 0 {
			if scenarios, err = uc.deps.Ideas.Ideas(ctx, previous, underlyings); err != nil {
				return err
			}
		}
		var tickers []string
		for _, i := range items {
			tickers = append(tickers, i.Ticker)
		}
		for _, s := range scenarios {
			for _, l := range s.Legs {
				tickers = append(tickers, l.Ticker)
			}
		}
		slices.Sort(tickers)
		quotes, err := uc.deps.Live.Latest(ctx, user, slices.Compact(tickers))
		if err != nil || len(quotes) == 0 {
			return err
		}
		rule, err := uc.rule(ctx, user)
		if err != nil {
			return err
		}
		added, err := uc.check(ctx, tenant, user, items, scenarios, quotes, rule, today, now, origin)
		if err != nil {
			return err
		}
		return uc.deps.record(ctx, func() (events.Event, error) { return events.NewQuotesChecked(tenant, today, added, origin, now) })
	})
}

func (uc *CheckLive) rule(ctx context.Context, user uuid.UUID) (alerts.Rule, error) {
	rules, err := uc.deps.Notifications.Rules(ctx)
	if err != nil {
		return alerts.Rule{}, err
	}
	for _, r := range rules {
		if r.UserID == user {
			return r, nil
		}
	}
	return alerts.DefaultRule, nil
}

func (uc *CheckLive) check(ctx context.Context, tenant, user uuid.UUID, items []watch.Item, scenarios []strategy.Scenario,
	quotes map[string]realtime.Quote, rule alerts.Rule, today, now time.Time, origin events.Origin) (int, error) {
	previous := calendar.PreviousSession(today)
	added := 0
	for _, item := range items {
		session := watch.Session{Date: today, Previous: previous}
		quotedAt := map[string]time.Time{}
		for _, s := range scenarios {
			if s.Underlying != item.Ticker {
				continue
			}
			session.Earlier = append(session.Earlier, IdeaOf(s))
			if priced, at, ok := priceLive(s, quotes, now); ok {
				session.Ideas = append(session.Ideas, IdeaOf(priced))
				quotedAt[string(s.Structure)] = at
			}
		}
		share, levels := quotes[item.Ticker], alerts.Rule{RuleInput: alerts.RuleInput{WatchLevels: rule.WatchLevels}}
		if bar, ok := sessionBar(share, today, now); ok && rule.WatchLevels && (item.BuyBelow != nil || item.SellAbove != nil) {
			session.Bar = &bar
			daily, err := uc.deps.Bars.Bars(ctx, item.Ticker, previous, 1)
			if err != nil {
				return 0, err
			}
			if n := len(daily); n > 0 && daily[n-1].Date.Equal(previous) {
				session.Before = &daily[n-1].Bar
			}
		} else {
			levels = alerts.Rule{}
		}
		for _, n := range watch.Check(item, levels, session) {
			at := quotedAt[n.Structure]
			if n.Kind == alerts.LevelReached {
				at = share.QuotedAt
			}
			n.ID, n.UserID, n.CreatedAt, n.Source, n.QuotedAt = uuid.Must(uuid.NewV7()), user, now, alerts.Profit, &at
			ok, err := uc.deps.Notifications.AddNotification(ctx, tenant, n)
			if err != nil {
				return 0, err
			}
			if !ok {
				continue
			}
			added++
			if rule.Telegram {
				if err := uc.deps.record(ctx, func() (events.Event, error) {
					return events.NewNotificationCreated(tenant, n.ID, user, origin, now)
				}); err != nil {
					return 0, err
				}
			}
		}
	}
	return added, nil
}

// priceLive puts the quotes of Profit on every leg of an idea: the ask on a
// leg bought, the bid on a leg sold, and the time of the oldest. It fails
// when a leg has no fresh quote.
func priceLive(s strategy.Scenario, quotes map[string]realtime.Quote, now time.Time) (strategy.Scenario, time.Time, bool) {
	legs := slices.Clone(s.Legs)
	var oldest time.Time
	for i, l := range legs {
		q, ok := quotes[l.Ticker]
		if !ok || !q.Fresh(now) {
			return s, time.Time{}, false
		}
		price, ok := q.PriceFor(l.Side == strategy.Buy, now)
		if !ok {
			return s, time.Time{}, false
		}
		legs[i].Price = price
		if oldest.IsZero() || q.QuotedAt.Before(oldest) {
			oldest = q.QuotedAt
		}
	}
	s.Legs = legs
	return s, oldest, true
}

// sessionBar is the session so far of a share, from a fresh quote with the
// low and the high of the day.
func sessionBar(q realtime.Quote, today, now time.Time) (chart.Bar, bool) {
	if q.Ticker == "" || !q.Fresh(now) || q.Low == nil || q.High == nil || q.Last == nil {
		return chart.Bar{}, false
	}
	open := *q.Last
	if q.Open != nil {
		open = *q.Open
	}
	return chart.Bar{Date: today, Open: open, High: *q.High, Low: *q.Low, Close: *q.Last}, true
}
