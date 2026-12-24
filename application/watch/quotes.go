package watch

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
)

// CheckQuotes prices, during the session, the ideas of the last session whose
// entry users follow, from the delayed quotes of B3. An entry reached is told
// once a day, with the check after the session.
type CheckQuotes struct{ deps Deps }

// NewCheckQuotes wires the use case.
func NewCheckQuotes(deps Deps) *CheckQuotes { return &CheckQuotes{deps} }

// Execute checks every tenant in a transaction of its own. ctx must carry no
// transaction.
func (uc *CheckQuotes) Execute(ctx context.Context, origin events.Origin) error {
	now := uc.deps.Clock.Now()
	today := calendar.Today(now)
	if !calendar.IsSession(today) {
		return nil
	}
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
			return uc.checkTenant(ctx, tenant, today, now, origin)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (uc *CheckQuotes) checkTenant(ctx context.Context, tenant uuid.UUID, today, now time.Time, origin events.Origin) error {
	all, err := uc.deps.Items.All(ctx)
	if err != nil {
		return err
	}
	var underlyings []string
	for _, items := range all {
		for _, i := range items {
			if len(i.Entries) > 0 && !slices.Contains(underlyings, i.Ticker) {
				underlyings = append(underlyings, i.Ticker)
			}
		}
	}
	added := 0
	if len(underlyings) > 0 {
		if added, err = uc.priceEntries(ctx, tenant, all, underlyings, today, now, origin); err != nil {
			return err
		}
	}
	return uc.deps.record(ctx, func() (events.Event, error) { return events.NewQuotesChecked(tenant, today, added, origin, now) })
}

func (uc *CheckQuotes) priceEntries(ctx context.Context, tenant uuid.UUID, all map[uuid.UUID][]watch.Item, underlyings []string,
	today, now time.Time, origin events.Origin) (int, error) {
	slices.Sort(underlyings)
	previous := calendar.PreviousSession(today)
	scenarios, err := uc.deps.Ideas.Ideas(ctx, previous, underlyings)
	if err != nil {
		return 0, err
	}
	var tickers []string
	for _, s := range scenarios {
		for _, l := range s.Legs {
			if !slices.Contains(tickers, l.Ticker) {
				tickers = append(tickers, l.Ticker)
			}
		}
	}
	quotes, err := uc.deps.Quotes.DelayedQuotes(ctx, tickers)
	if err != nil {
		return 0, err
	}
	sessions := map[string]watch.Session{}
	quotedAt := map[string]time.Time{}
	for _, s := range scenarios {
		session := sessions[s.Underlying]
		session.Date, session.Previous = today, previous
		session.Earlier = append(session.Earlier, IdeaOf(s))
		if priced, at, ok := reprice(s, quotes, today); ok {
			session.Ideas = append(session.Ideas, IdeaOf(priced))
			quotedAt[s.Underlying+"/"+string(s.Structure)] = at
		}
		sessions[s.Underlying] = session
	}
	rules := map[uuid.UUID]alerts.Rule{}
	found, err := uc.deps.Notifications.Rules(ctx)
	if err != nil {
		return 0, err
	}
	for _, r := range found {
		rules[r.UserID] = r
	}
	added := 0
	for user, items := range all {
		for _, item := range items {
			s, ok := sessions[item.Ticker]
			if !ok {
				continue
			}
			for _, n := range watch.Check(item, alerts.Rule{}, s) {
				at := quotedAt[item.Ticker+"/"+n.Structure]
				n.ID, n.UserID, n.CreatedAt, n.Source, n.QuotedAt = uuid.Must(uuid.NewV7()), user, now, alerts.DelayedB3, &at
				ok, err := uc.deps.Notifications.AddNotification(ctx, tenant, n)
				if err != nil {
					return 0, err
				}
				if !ok {
					continue
				}
				added++
				if rule, has := rules[user]; has && rule.Telegram {
					if err := uc.deps.record(ctx, func() (events.Event, error) {
						return events.NewNotificationCreated(tenant, n.ID, user, origin, now)
					}); err != nil {
						return 0, err
					}
				}
			}
		}
	}
	return added, nil
}

// reprice puts the delayed quotes of today on every leg of an idea, and the
// time of the oldest of them. It fails when a leg has no quote of today.
func reprice(s strategy.Scenario, quotes map[string]market.DelayedQuote, today time.Time) (strategy.Scenario, time.Time, bool) {
	legs := slices.Clone(s.Legs)
	var oldest time.Time
	for i, l := range legs {
		q, ok := quotes[l.Ticker]
		if !ok || !calendar.Today(q.FetchedAt).Equal(today) || !(q.Price > 0) {
			return s, time.Time{}, false
		}
		legs[i].Price = q.Price
		if oldest.IsZero() || q.FetchedAt.Before(oldest) {
			oldest = q.FetchedAt
		}
	}
	s.Legs = legs
	return s, oldest, true
}
