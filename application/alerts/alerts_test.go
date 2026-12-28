package alerts_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/alerts"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
)

var origin = events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}

type recorded struct {
	tenant uuid.UUID
	typ    string
}

// world keeps the alerts of several tenants in memory and checks that each is
// reached only in a transaction of its own tenant.
type world struct {
	tenant  uuid.UUID // of the open transaction
	rules   map[uuid.UUID][]alerts.Rule
	notes   map[uuid.UUID][]alerts.Notification
	chats   map[uuid.UUID]int64
	codes   map[string]alerts.Tenancy
	events  []recorded
	values  map[string]string
	sent    map[int64][]string
	sendErr error
	nested  bool
}

func newWorld() *world {
	return &world{rules: map[uuid.UUID][]alerts.Rule{}, notes: map[uuid.UUID][]alerts.Notification{}, chats: map[uuid.UUID]int64{},
		codes: map[string]alerts.Tenancy{}, sent: map[int64][]string{},
		values: map[string]string{settings.TelegramBotToken: "1:x", settings.TelegramBotUsername: "b3core_bot", settings.PublicURL: "https://b3.example.com"}}
}

func (w *world) WithTenant(ctx context.Context, id uuid.UUID, fn func(context.Context) error) error {
	if w.tenant != uuid.Nil {
		w.nested = true
	}
	w.tenant = id
	defer func() { w.tenant = uuid.Nil }()
	return fn(ctx)
}
func (w *world) Now() time.Time { return time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC) }
func (w *world) Record(_ context.Context, e events.Event) error {
	w.events = append(w.events, recorded{e.TenantID, e.Type})
	return nil
}
func (w *world) All(context.Context) (map[string]string, error) {
	if w.tenant != settings.SystemTenant {
		return nil, errors.New("settings belong to the system tenant")
	}
	return w.values, nil
}

// Repository.
func (w *world) Rule(_ context.Context, user uuid.UUID) (alerts.Rule, error) {
	for _, r := range w.rules[w.tenant] {
		if r.UserID == user {
			return r, nil
		}
	}
	return alerts.Rule{}, alerts.ErrNoRule
}
func (w *world) SaveRule(_ context.Context, tenant uuid.UUID, r alerts.Rule) error {
	w.rules[tenant] = slices.DeleteFunc(w.rules[tenant], func(o alerts.Rule) bool { return o.UserID == r.UserID })
	w.rules[tenant] = append(w.rules[tenant], r)
	return nil
}
func (w *world) RemoveRule(_ context.Context, user uuid.UUID) (bool, error) {
	n := len(w.rules[w.tenant])
	w.rules[w.tenant] = slices.DeleteFunc(w.rules[w.tenant], func(o alerts.Rule) bool { return o.UserID == user })
	return n != len(w.rules[w.tenant]), nil
}
func (w *world) Rules(context.Context) ([]alerts.Rule, error) { return w.rules[w.tenant], nil }
func (w *world) Tenants(_ context.Context, ticker string, d chart.Direction, k chart.SignalKind) ([]uuid.UUID, error) {
	if w.tenant != settings.SystemTenant {
		return nil, errors.New("tenants are found from the system tenant")
	}
	var out []uuid.UUID
	for tenant, rules := range w.rules {
		for _, r := range rules {
			if r.Matches(ticker, chart.RSIEarlyBreakout, d, k) && !slices.Contains(out, tenant) {
				out = append(out, tenant)
			}
		}
	}
	return out, nil
}
func (w *world) AddNotification(_ context.Context, tenant uuid.UUID, n alerts.Notification) (bool, error) {
	if tenant != w.tenant {
		return false, errors.New("wrong tenant")
	}
	for _, o := range w.notes[tenant] {
		if o.UserID == n.UserID && o.Ticker == n.Ticker && o.Kind == n.Kind && o.Date.Equal(n.Date) && o.Direction == n.Direction {
			return false, nil
		}
	}
	w.notes[tenant] = append(w.notes[tenant], n)
	return true, nil
}
func (w *world) Notifications(_ context.Context, user uuid.UUID, limit int) ([]alerts.Notification, int, error) {
	var out []alerts.Notification
	unread := 0
	for _, n := range w.notes[w.tenant] {
		if n.UserID == user {
			out = append(out, n)
			if n.ReadAt == nil {
				unread++
			}
		}
	}
	return out[:min(limit, len(out))], unread, nil
}
func (w *world) Previews(_ context.Context, user uuid.UUID, session time.Time, limit int) ([]alerts.Notification, error) {
	var out []alerts.Notification
	for _, n := range w.notes[w.tenant] {
		if n.UserID == user && n.Kind == alerts.Previewed && n.Date.Equal(session) {
			out = append(out, n)
		}
	}
	return out[:min(limit, len(out))], nil
}
func (w *world) Notification(_ context.Context, id uuid.UUID) (alerts.Notification, error) {
	for _, n := range w.notes[w.tenant] {
		if n.ID == id {
			return n, nil
		}
	}
	return alerts.Notification{}, alerts.ErrNotFound
}
func (w *world) MarkRead(_ context.Context, user uuid.UUID, at time.Time) (int, error) {
	n := 0
	for i := range w.notes[w.tenant] {
		if note := &w.notes[w.tenant][i]; note.UserID == user && note.ReadAt == nil {
			note.ReadAt = &at
			n++
		}
	}
	return n, nil
}

// Chats.
func (w *world) Chat(_ context.Context, user uuid.UUID) (int64, error) {
	if chat, ok := w.chats[user]; ok {
		return chat, nil
	}
	return 0, alerts.ErrNotLinked
}
func (w *world) SaveCode(_ context.Context, owner alerts.Tenancy, hash []byte, _ time.Time) error {
	w.codes[string(hash)] = owner
	return nil
}
func (w *world) CodeOwner(_ context.Context, hash []byte) (alerts.Tenancy, bool, error) {
	if w.tenant != settings.SystemTenant {
		return alerts.Tenancy{}, false, errors.New("codes are found from the system tenant")
	}
	owner, ok := w.codes[string(hash)]
	return owner, ok, nil
}
func (w *world) Link(_ context.Context, owner alerts.Tenancy, chat int64) error {
	if owner.TenantID != w.tenant {
		return errors.New("wrong tenant")
	}
	w.chats[owner.UserID] = chat
	for k, o := range w.codes {
		if o == owner {
			delete(w.codes, k)
		}
	}
	return nil
}
func (w *world) Unlink(_ context.Context, user uuid.UUID) (bool, error) {
	_, ok := w.chats[user]
	delete(w.chats, user)
	return ok, nil
}

// Messenger.
func (w *world) Send(_ context.Context, chat int64, text string) error {
	if w.tenant != uuid.Nil {
		return errors.New("a message must not hold a transaction open")
	}
	if w.sendErr != nil {
		return w.sendErr
	}
	w.sent[chat] = append(w.sent[chat], text)
	return nil
}

func (w *world) deps() app.Deps {
	return app.Deps{Transactor: w, Repository: w, Chats: w, Messenger: w, Settings: w, Recorder: w, Clock: w}
}

func user(tenant uuid.UUID) identity.Identity {
	return identity.Identity{TenantID: tenant, UserID: uuid.New(), Role: identity.RoleOwner}
}

func types(rs []recorded) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.typ
	}
	return out
}

func TestRulesAreSavedReadAndRemoved(t *testing.T) {
	w := newWorld()
	ana := user(uuid.New())
	rules := app.NewRules(w.deps())
	if _, err := rules.Get(t.Context(), ana); !errors.Is(err, alerts.ErrNoRule) {
		t.Fatalf("Get() before = %v", err)
	}
	if _, err := rules.Save(t.Context(), app.SaveRuleInput{User: ana, Rule: alerts.RuleInput{}, Origin: origin}); !errors.Is(err, alerts.ErrInvalidRule) {
		t.Errorf("empty rule: %v", err)
	}
	saved, err := rules.Save(t.Context(), app.SaveRuleInput{User: ana, Rule: alerts.RuleInput{Bullish: true, Tickers: []string{"VALE3", "PETR4"}}, Origin: origin})
	if err != nil || !slices.Equal(saved.Tickers, []string{"PETR4", "VALE3"}) || !saved.UpdatedAt.Equal(w.Now()) {
		t.Fatalf("Save() = %+v, %v", saved, err)
	}
	got, err := rules.Get(t.Context(), ana)
	if err != nil || got.UserID != ana.UserID {
		t.Errorf("Get() = %+v, %v", got, err)
	}
	if err := rules.Remove(t.Context(), ana, origin); err != nil {
		t.Fatal(err)
	}
	if err := rules.Remove(t.Context(), ana, origin); !errors.Is(err, alerts.ErrNoRule) {
		t.Errorf("second Remove() = %v", err)
	}
	if want := []string{"alert.rule.saved", "alert.rule.removed"}; !slices.Equal(types(w.events), want) || w.events[0].tenant != ana.TenantID {
		t.Errorf("events = %v", w.events)
	}
}

func TestASignalNotifiesTheUsersWhoAskedForIt(t *testing.T) {
	w := newWorld()
	tenantA, tenantB := uuid.New(), uuid.New()
	ana, bia, caio := user(tenantA), user(tenantA), user(tenantB)
	w.rules[tenantA] = []alerts.Rule{
		{UserID: ana.UserID, RuleInput: alerts.RuleInput{Bullish: true, Telegram: true}},
		{UserID: bia.UserID, RuleInput: alerts.RuleInput{Bearish: true}},
	}
	w.rules[tenantB] = []alerts.Rule{{UserID: caio.UserID, RuleInput: alerts.RuleInput{Bullish: true, Tickers: []string{"PETR4"}}}}
	notify := app.NewNotify(w.deps())
	signal := events.SignalPayload{Ticker: "PETR4", Setup: "rsi_early_breakout", Direction: "bullish", Date: "2026-12-23", Level: new(38.5)}
	if err := notify.Execute(t.Context(), chart.SignalDetected, signal, origin); err != nil {
		t.Fatal(err)
	}
	if w.nested {
		t.Error("a transaction was opened inside another")
	}
	if len(w.notes[tenantA]) != 1 || w.notes[tenantA][0].UserID != ana.UserID || len(w.notes[tenantB]) != 1 ||
		*w.notes[tenantB][0].Level != 38.5 || w.notes[tenantB][0].Kind != alerts.Detected || w.notes[tenantB][0].ID == uuid.Nil {
		t.Fatalf("notes = %+v", w.notes)
	}
	// Only ana wants Telegram.
	if len(w.events) != 1 || w.events[0] != (recorded{tenantA, "alert.notification.created"}) {
		t.Errorf("events = %v", w.events)
	}
	// A redelivered event adds nothing.
	if err := notify.Execute(t.Context(), chart.SignalDetected, signal, origin); err != nil || len(w.notes[tenantA]) != 1 || len(w.events) != 1 {
		t.Errorf("again: %v, %+v, %v", err, w.notes, w.events)
	}
	// A confirmation needs its own choice.
	confirmed := signal
	confirmed.ConfirmedOn = "2026-12-24"
	if err := notify.Execute(t.Context(), chart.SignalConfirmed, confirmed, origin); err != nil || len(w.notes[tenantA]) != 1 {
		t.Errorf("confirmation: %v, %+v", err, w.notes)
	}
	if err := notify.Execute(t.Context(), chart.SignalDetected, events.SignalPayload{Ticker: "PETR4", Setup: "rsi_early_breakout",
		Direction: "bullish", Date: "x"}, origin); err == nil {
		t.Error("a bad date passes")
	}
	// The rules are about breakouts: a divergence reaches only those who watch the share.
	before := len(w.notes[tenantB])
	divergence := signal
	divergence.Setup, divergence.Date = "rsi_divergence", "2026-12-22"
	if err := notify.Execute(t.Context(), chart.SignalDetected, divergence, origin); err != nil || len(w.notes[tenantB]) != before {
		t.Errorf("divergence: %v, %+v", err, w.notes)
	}
}

func TestTheInboxListsAndMarksRead(t *testing.T) {
	w := newWorld()
	ana := user(uuid.New())
	w.notes[ana.TenantID] = []alerts.Notification{{ID: uuid.New(), UserID: ana.UserID}, {ID: uuid.New(), UserID: ana.UserID}, {ID: uuid.New(), UserID: uuid.New()}}
	inbox := app.NewInbox(w.deps())
	got, err := inbox.List(t.Context(), ana, 1)
	if err != nil || len(got.Items) != 1 || got.Unread != 2 {
		t.Fatalf("List() = %+v, %v", got, err)
	}
	if n, err := inbox.MarkRead(t.Context(), ana, origin); err != nil || n != 2 {
		t.Errorf("MarkRead() = %d, %v", n, err)
	}
	if n, _ := inbox.MarkRead(t.Context(), ana, origin); n != 0 {
		t.Errorf("again = %d", n)
	}
	if want := []string{"alert.notifications.read"}; !slices.Equal(types(w.events), want) {
		t.Errorf("events = %v", w.events)
	}
}

func TestTelegramIsLinkedWithACode(t *testing.T) {
	w := newWorld()
	ana := user(uuid.New())
	telegram := app.NewTelegram(w.deps())
	status, err := telegram.Status(t.Context(), ana)
	if err != nil || !status.Available || status.Linked {
		t.Fatalf("Status() = %+v, %v", status, err)
	}
	link, err := telegram.Link(t.Context(), ana, origin)
	if err != nil || !strings.HasPrefix(link.URL, "https://t.me/b3core_bot?start=") || !link.ExpiresAt.Equal(w.Now().Add(alerts.CodeLifetime)) {
		t.Fatalf("Link() = %+v, %v", link, err)
	}
	code := strings.TrimPrefix(link.URL, "https://t.me/b3core_bot?start=")
	chat := app.NewLinkChat(w.deps())
	if ok, err := chat.Execute(t.Context(), "/start wrong", 42); err != nil || ok {
		t.Errorf("wrong code = %v, %v", ok, err)
	}
	if ok, err := chat.Execute(t.Context(), "/start "+code, 42); err != nil || !ok || w.chats[ana.UserID] != 42 {
		t.Fatalf("LinkChat() = %v, %v, chats %v", ok, err, w.chats)
	}
	if ok, _ := chat.Execute(t.Context(), "/start "+code, 43); ok {
		t.Error("a code links twice")
	}
	if status, _ := telegram.Status(t.Context(), ana); !status.Linked {
		t.Error("not linked")
	}
	if err := telegram.Unlink(t.Context(), ana, origin); err != nil || len(w.chats) != 0 {
		t.Errorf("Unlink() = %v", err)
	}
	if err := telegram.Unlink(t.Context(), ana, origin); !errors.Is(err, alerts.ErrNotLinked) {
		t.Errorf("second Unlink() = %v", err)
	}
	want := []string{"alert.telegram.link_requested", "alert.telegram.linked", "alert.telegram.unlinked"}
	if !slices.Equal(types(w.events), want) || w.events[1].tenant != ana.TenantID {
		t.Errorf("events = %v", w.events)
	}
	if w.nested {
		t.Error("a transaction was opened inside another")
	}
}

func TestTelegramNeedsABot(t *testing.T) {
	w := newWorld()
	delete(w.values, settings.TelegramBotUsername)
	telegram := app.NewTelegram(w.deps())
	if status, _ := telegram.Status(t.Context(), user(uuid.New())); status.Available {
		t.Error("available without a bot")
	}
	if _, err := telegram.Link(t.Context(), user(uuid.New()), origin); !errors.Is(err, alerts.ErrTelegramUnavailable) {
		t.Errorf("Link() = %v", err)
	}
}

func TestDeliverSendsTheNotification(t *testing.T) {
	w := newWorld()
	ana := user(uuid.New())
	note := alerts.Notification{ID: uuid.New(), UserID: ana.UserID, Kind: alerts.Detected, Ticker: "PETR4", Setup: chart.RSIEarlyBreakout,
		Direction: chart.Bullish, Date: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), Level: new(38.5)}
	w.notes[ana.TenantID] = []alerts.Notification{note}
	deliver := app.NewDeliver(w.deps())
	payload := events.NotificationPayload{NotificationID: note.ID, UserID: ana.UserID}
	// Without a chat there is nobody to send to.
	if err := deliver.Execute(t.Context(), ana.TenantID, payload, origin); err != nil || len(w.sent) != 0 {
		t.Fatalf("no chat: %v, %v", err, w.sent)
	}
	w.chats[ana.UserID] = 42
	if err := deliver.Execute(t.Context(), ana.TenantID, payload, origin); err != nil || len(w.sent[42]) != 1 ||
		!strings.Contains(w.sent[42][0], "https://b3.example.com/assets/PETR4") {
		t.Fatalf("sent = %v, %v", w.sent, err)
	}
	// A bot without a token skips the message.
	w.sendErr = alerts.ErrTelegramUnavailable
	if err := deliver.Execute(t.Context(), ana.TenantID, payload, origin); err != nil {
		t.Errorf("no bot: %v", err)
	}
	// A blocked bot ends the link.
	w.sendErr = alerts.ErrBlocked
	if err := deliver.Execute(t.Context(), ana.TenantID, payload, origin); err != nil || len(w.chats) != 0 {
		t.Errorf("blocked: %v, %v", err, w.chats)
	}
	if want := []string{"alert.telegram.unlinked"}; !slices.Equal(types(w.events), want) {
		t.Errorf("events = %v", w.events)
	}
	// Any other failure is tried again.
	w.chats[ana.UserID], w.sendErr = 42, errors.New("timeout")
	if err := deliver.Execute(t.Context(), ana.TenantID, payload, origin); err == nil {
		t.Error("a failure is hidden")
	}
	if w.nested {
		t.Error("a transaction was opened inside another")
	}
}

// The previews are of the session of São Paulo: at 22:00 UTC of the 23rd it
// is still the 23rd there.
func TestTheInboxListsThePreviewsOfTheSession(t *testing.T) {
	w := newWorld()
	ana := user(uuid.New())
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	w.notes[ana.TenantID] = []alerts.Notification{
		{ID: uuid.New(), UserID: ana.UserID, Kind: alerts.Previewed, Date: day},
		{ID: uuid.New(), UserID: ana.UserID, Kind: alerts.Previewed, Date: day.AddDate(0, 0, -1)},
		{ID: uuid.New(), UserID: ana.UserID, Kind: alerts.Detected, Date: day}}
	got, err := app.NewInbox(w.deps()).Previews(t.Context(), ana)
	if err != nil || len(got) != 1 || got[0].ID != w.notes[ana.TenantID][0].ID {
		t.Errorf("Previews() = %+v, %v", got, err)
	}
}
