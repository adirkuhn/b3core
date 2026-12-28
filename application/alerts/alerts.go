// Package alerts contains the use cases that tell users about signals.
package alerts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
)

// Settings reads the platform settings.
type Settings interface {
	All(ctx context.Context) (map[string]string, error)
}

// Deps are what the use cases of alerts need.
type Deps struct {
	Transactor application.Transactor
	Repository alerts.Repository
	Chats      alerts.Chats
	Messenger  alerts.Messenger
	Settings   Settings
	Recorder   events.Recorder
	Clock      application.Clock
}

func (d Deps) values(ctx context.Context) (settings.Values, error) {
	var values map[string]string
	err := d.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		values, err = d.Settings.All(ctx)
		return err
	})
	return settings.Values(values), err
}

// record builds an event and records it in the transaction.
func (d Deps) record(ctx context.Context, build func() (events.Event, error)) error {
	event, err := build()
	if err != nil {
		return err
	}
	return d.Recorder.Record(ctx, event)
}

// Rules reads and changes the rule of a user.
type Rules struct{ deps Deps }

// NewRules wires the use case.
func NewRules(deps Deps) *Rules { return &Rules{deps} }

// SaveRuleInput is a new rule of the user.
type SaveRuleInput struct {
	User   identity.Identity
	Rule   alerts.RuleInput
	Origin events.Origin
}

// Get returns the rule of the user, or alerts.ErrNoRule.
func (uc *Rules) Get(ctx context.Context, user identity.Identity) (alerts.Rule, error) {
	var rule alerts.Rule
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		rule, err = uc.deps.Repository.Rule(ctx, user.UserID)
		return err
	})
	return rule, err
}

// Save replaces the rule of the user.
func (uc *Rules) Save(ctx context.Context, in SaveRuleInput) (alerts.Rule, error) {
	rule, err := alerts.NewRule(in.User.UserID, in.Rule)
	if err != nil {
		return alerts.Rule{}, err
	}
	rule.UpdatedAt = uc.deps.Clock.Now()
	err = uc.deps.Transactor.WithTenant(ctx, in.User.TenantID, func(ctx context.Context) error {
		if err := uc.deps.Repository.SaveRule(ctx, in.User.TenantID, rule); err != nil {
			return err
		}
		return uc.deps.record(ctx, func() (events.Event, error) {
			return events.NewAlertRuleSaved(in.User.TenantID, in.User.UserID, in.Origin, rule.UpdatedAt)
		})
	})
	return rule, err
}

// Remove ends the alerts of the user, or returns alerts.ErrNoRule.
func (uc *Rules) Remove(ctx context.Context, user identity.Identity, origin events.Origin) error {
	return uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		removed, err := uc.deps.Repository.RemoveRule(ctx, user.UserID)
		if err != nil {
			return err
		}
		if !removed {
			return alerts.ErrNoRule
		}
		return uc.deps.record(ctx, func() (events.Event, error) {
			return events.NewAlertRuleRemoved(user.TenantID, user.UserID, origin, uc.deps.Clock.Now())
		})
	})
}

// Notify turns a signal into the notifications of the users who asked for it.
type Notify struct{ deps Deps }

// NewNotify wires the use case.
func NewNotify(deps Deps) *Notify { return &Notify{deps} }

// Execute adds the notifications of every tenant in a transaction of its
// own. A notification that exists is left alone, so a redelivered signal adds
// nothing. ctx must carry no transaction.
func (uc *Notify) Execute(ctx context.Context, kind chart.SignalKind, signal events.SignalPayload, origin events.Origin) error {
	// The rules are about breakouts: the watchlist tells the other setups.
	if chart.SetupName(signal.Setup) != chart.RSIEarlyBreakout {
		return nil
	}
	note, err := notificationOf(kind, signal)
	if err != nil {
		return err
	}
	var tenants []uuid.UUID
	err = uc.deps.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		tenants, err = uc.deps.Repository.Tenants(ctx, note.Ticker, note.Direction, kind)
		return err
	})
	if err != nil {
		return fmt.Errorf("find tenants: %w", err)
	}
	for _, tenant := range tenants {
		if err := uc.deps.Transactor.WithTenant(ctx, tenant, func(ctx context.Context) error {
			return uc.notifyTenant(ctx, tenant, kind, note, origin)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (uc *Notify) notifyTenant(ctx context.Context, tenant uuid.UUID, kind chart.SignalKind, note alerts.Notification, origin events.Origin) error {
	rules, err := uc.deps.Repository.Rules(ctx)
	if err != nil {
		return err
	}
	now := uc.deps.Clock.Now()
	for _, rule := range rules {
		if !rule.Matches(note.Ticker, note.Setup, note.Direction, kind) {
			continue
		}
		n := note
		n.ID, n.UserID, n.CreatedAt = uuid.Must(uuid.NewV7()), rule.UserID, now
		added, err := uc.deps.Repository.AddNotification(ctx, tenant, n)
		if err != nil {
			return err
		}
		if !added || !rule.Telegram {
			continue
		}
		if err := uc.deps.record(ctx, func() (events.Event, error) {
			return events.NewNotificationCreated(tenant, n.ID, n.UserID, origin, now)
		}); err != nil {
			return err
		}
	}
	return nil
}

func notificationOf(kind chart.SignalKind, s events.SignalPayload) (alerts.Notification, error) {
	date, err := time.Parse(time.DateOnly, s.Date)
	if err != nil {
		return alerts.Notification{}, fmt.Errorf("signal date: %w", err)
	}
	n := alerts.Notification{Kind: alerts.KindOf(kind), Ticker: s.Ticker, Setup: chart.SetupName(s.Setup), Direction: chart.Direction(s.Direction),
		Date: date, Level: s.Level}
	if kind == chart.SignalConfirmed {
		on, err := time.Parse(time.DateOnly, s.ConfirmedOn)
		if err != nil {
			return alerts.Notification{}, fmt.Errorf("confirmation date: %w", err)
		}
		n.ConfirmedOn = &on
	}
	return n, nil
}

// Inbox shows the notifications of a user.
type Inbox struct{ deps Deps }

// NewInbox wires the use case.
func NewInbox(deps Deps) *Inbox { return &Inbox{deps} }

// Listed is the latest notifications and how many are unread.
type Listed struct {
	Items  []alerts.Notification
	Unread int
}

// List returns the latest notifications of the user.
func (uc *Inbox) List(ctx context.Context, user identity.Identity, limit int) (Listed, error) {
	var out Listed
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		out.Items, out.Unread, err = uc.deps.Repository.Notifications(ctx, user.UserID, limit)
		return err
	})
	return out, err
}

// MaxPreviews bounds the previews of a session that are listed.
const MaxPreviews = 50

// Previews returns the previews of the user of the session of today, in São
// Paulo, newest first.
func (uc *Inbox) Previews(ctx context.Context, user identity.Identity) ([]alerts.Notification, error) {
	today := calendar.Today(uc.deps.Clock.Now())
	var out []alerts.Notification
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		out, err = uc.deps.Repository.Previews(ctx, user.UserID, today, MaxPreviews)
		return err
	})
	return out, err
}

// MarkRead marks every unread notification of the user read and returns how many.
func (uc *Inbox) MarkRead(ctx context.Context, user identity.Identity, origin events.Origin) (int, error) {
	var n int
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		now := uc.deps.Clock.Now()
		if n, err = uc.deps.Repository.MarkRead(ctx, user.UserID, now); err != nil || n == 0 {
			return err
		}
		return uc.deps.record(ctx, func() (events.Event, error) {
			return events.NewNotificationsRead(user.TenantID, user.UserID, n, origin, now)
		})
	})
	return n, err
}

// Telegram links the Telegram chat of a user.
type Telegram struct{ deps Deps }

// NewTelegram wires the use case.
func NewTelegram(deps Deps) *Telegram { return &Telegram{deps} }

// TelegramStatus tells whether a bot is configured and the user linked a chat.
type TelegramStatus struct {
	Available bool
	Linked    bool
}

// TelegramLink opens the bot with a code that links the chat.
type TelegramLink struct {
	URL       string
	ExpiresAt time.Time
}

func available(values settings.Values) (string, bool) {
	token, username := values.Telegram()
	if token == "" {
		return "", false
	}
	_, ok := alerts.BotLink(username, "x")
	return username, ok
}

// Status tells what the user can do with Telegram.
func (uc *Telegram) Status(ctx context.Context, user identity.Identity) (TelegramStatus, error) {
	values, err := uc.deps.values(ctx)
	if err != nil {
		return TelegramStatus{}, err
	}
	var status TelegramStatus
	_, status.Available = available(values)
	err = uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		_, err := uc.deps.Chats.Chat(ctx, user.UserID)
		status.Linked = err == nil
		if errors.Is(err, alerts.ErrNotLinked) {
			return nil
		}
		return err
	})
	return status, err
}

// Link returns a link to the bot with a new code.
func (uc *Telegram) Link(ctx context.Context, user identity.Identity, origin events.Origin) (TelegramLink, error) {
	values, err := uc.deps.values(ctx)
	if err != nil {
		return TelegramLink{}, err
	}
	username, ok := available(values)
	if !ok {
		return TelegramLink{}, alerts.ErrTelegramUnavailable
	}
	code, hash, err := alerts.NewCode()
	if err != nil {
		return TelegramLink{}, err
	}
	link, _ := alerts.BotLink(username, code)
	now := uc.deps.Clock.Now()
	expires := now.Add(alerts.CodeLifetime)
	err = uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		if err := uc.deps.Chats.SaveCode(ctx, alerts.Tenancy{TenantID: user.TenantID, UserID: user.UserID}, hash, expires); err != nil {
			return err
		}
		return uc.deps.record(ctx, func() (events.Event, error) {
			return events.NewTelegramLinkRequested(user.TenantID, user.UserID, origin, now)
		})
	})
	return TelegramLink{URL: link, ExpiresAt: expires}, err
}

// Unlink ends the link of the user's chat, or returns alerts.ErrNotLinked.
func (uc *Telegram) Unlink(ctx context.Context, user identity.Identity, origin events.Origin) error {
	return uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		return unlink(ctx, uc.deps, alerts.Tenancy{TenantID: user.TenantID, UserID: user.UserID}, origin)
	})
}

func unlink(ctx context.Context, deps Deps, owner alerts.Tenancy, origin events.Origin) error {
	removed, err := deps.Chats.Unlink(ctx, owner.UserID)
	if err != nil {
		return err
	}
	if !removed {
		return alerts.ErrNotLinked
	}
	return deps.record(ctx, func() (events.Event, error) {
		return events.NewTelegramUnlinked(owner.TenantID, owner.UserID, origin, deps.Clock.Now())
	})
}

// LinkChat links the chat that sent a /start message with a valid code.
type LinkChat struct{ deps Deps }

// NewLinkChat wires the use case.
func NewLinkChat(deps Deps) *LinkChat { return &LinkChat{deps} }

// Execute returns false when the message holds no valid code.
func (uc *LinkChat) Execute(ctx context.Context, text string, chat int64) (bool, error) {
	code := alerts.StartCode(text)
	if code == "" {
		return false, nil
	}
	var owner alerts.Tenancy
	var found bool
	err := uc.deps.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		owner, found, err = uc.deps.Chats.CodeOwner(ctx, alerts.HashCode(code))
		return err
	})
	if err != nil || !found {
		return false, err
	}
	origin := events.Origin{ActorURI: identity.URI(owner.UserID), CorrelationID: uuid.Must(uuid.NewV7())}
	err = uc.deps.Transactor.WithTenant(ctx, owner.TenantID, func(ctx context.Context) error {
		if err := uc.deps.Chats.Link(ctx, owner, chat); err != nil {
			return err
		}
		return uc.deps.record(ctx, func() (events.Event, error) {
			return events.NewTelegramLinked(owner.TenantID, owner.UserID, origin, uc.deps.Clock.Now())
		})
	})
	return err == nil, err
}

// Deliver sends a notification to the Telegram chat of its user.
type Deliver struct{ deps Deps }

// NewDeliver wires the use case.
func NewDeliver(deps Deps) *Deliver { return &Deliver{deps} }

// Execute sends the message outside any transaction. Without a bot or a chat
// there is nothing to do; a blocked bot ends the link. ctx must carry no
// transaction.
func (uc *Deliver) Execute(ctx context.Context, tenant uuid.UUID, p events.NotificationPayload, origin events.Origin) error {
	var note alerts.Notification
	var chat int64
	err := uc.deps.Transactor.WithTenant(ctx, tenant, func(ctx context.Context) (err error) {
		if note, err = uc.deps.Repository.Notification(ctx, p.NotificationID); err != nil {
			return err
		}
		chat, err = uc.deps.Chats.Chat(ctx, note.UserID)
		return err
	})
	if errors.Is(err, alerts.ErrNotLinked) || errors.Is(err, alerts.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	values, err := uc.deps.values(ctx)
	if err != nil {
		return err
	}
	err = uc.deps.Messenger.Send(ctx, chat, note.Message(values.Get(settings.PublicURL)))
	switch {
	case errors.Is(err, alerts.ErrTelegramUnavailable):
		return nil
	case errors.Is(err, alerts.ErrBlocked):
		return uc.deps.Transactor.WithTenant(ctx, tenant, func(ctx context.Context) error {
			err := unlink(ctx, uc.deps, alerts.Tenancy{TenantID: tenant, UserID: note.UserID}, origin)
			if errors.Is(err, alerts.ErrNotLinked) {
				return nil
			}
			return err
		})
	}
	return err
}
