package events

import (
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// SignalPayload describes a signal of the scan.
type SignalPayload struct {
	Ticker      string   `json:"ticker" doc:"Ticker of the share"`
	Setup       string   `json:"setup" doc:"The setup, such as rsi_early_breakout"`
	Direction   string   `json:"direction" doc:"bullish or bearish"`
	Date        string   `json:"date" doc:"The session of the setup, as YYYY-MM-DD"`
	Level       *float64 `json:"level,omitempty" doc:"The price whose close beyond confirms the setup, absent for a re-entry in the Bollinger bands"`
	ConfirmedOn string   `json:"confirmed_on,omitempty" doc:"The session whose close confirmed it, as YYYY-MM-DD"`
}

// SignalPreviewPayload describes a setup that the session made at its price
// of now, before its close.
type SignalPreviewPayload struct {
	NotificationID uuid.UUID `json:"notification_id" doc:"The notification that tells it"`
	UserID         uuid.UUID `json:"user_id" doc:"The user whose Profit sent the price"`
	Ticker         string    `json:"ticker" doc:"Ticker of the share"`
	Setup          string    `json:"setup" doc:"The setup, such as rsi_early_breakout"`
	Direction      string    `json:"direction" doc:"bullish or bearish"`
	Date           string    `json:"date" doc:"The session, as YYYY-MM-DD"`
	Level          float64   `json:"level" doc:"The price whose close beyond would confirm it"`
	Price          float64   `json:"price" doc:"The last price of the share read"`
	QuotedAt       string    `json:"quoted_at" doc:"When Profit quoted it, in RFC 3339"`
}

// SwingScannedPayload counts what the scan of the swing trades found.
type SwingScannedPayload struct {
	Session string `json:"session" doc:"The scanned session, as YYYY-MM-DD"`
	Shares  int    `json:"shares" doc:"Number of shares read"`
	Ideas   int    `json:"ideas" doc:"Number of ideas made"`
	Cases   int    `json:"cases" doc:"Number of past trades that the odds count"`
}

// NotificationPayload identifies a notification.
type NotificationPayload struct {
	NotificationID uuid.UUID `json:"notification_id" doc:"The notification"`
	UserID         uuid.UUID `json:"user_id" doc:"The user it is for"`
}

// NotificationsReadPayload counts the notifications that a user read.
type NotificationsReadPayload struct {
	UserID uuid.UUID `json:"user_id" doc:"The user"`
	Count  int       `json:"count" doc:"Number of notifications marked read"`
}

// The types that the alerts consume.
const (
	TypeSignalDetected      = "chart.signal.detected"
	TypeSignalConfirmed     = "chart.signal.confirmed"
	TypeNotificationCreated = "alert.notification.created"
)

var (
	signalDetected = define(Definition{
		Type: TypeSignalDetected, SchemaVersion: 1,
		Description: "The scan after a session found a setup of a share in that session.", Payload: SignalPayload{},
	})
	signalConfirmed = define(Definition{
		Type: TypeSignalConfirmed, SchemaVersion: 1,
		Description: "The close of a session went beyond the level of a pending setup.", Payload: SignalPayload{},
	})
	swingScanned = define(Definition{
		Type: "chart.swing.scanned", SchemaVersion: 1,
		Description: "The ideas of swing trades of a session replaced those of the session before.", Payload: SwingScannedPayload{},
	})
	notificationCreated = define(Definition{
		Type: TypeNotificationCreated, SchemaVersion: 1,
		Description: "A signal matched the alert rule of a user who wants it on Telegram as well.", Payload: NotificationPayload{},
	})
	signalPreviewed = define(Definition{
		Type: "chart.signal.previewed", SchemaVersion: 1,
		Description: "The session, read at the price of now from the Profit of a user, made a setup of a share it watches; the close confirms it or not.",
		Payload:     SignalPreviewPayload{},
	})
	notificationsRead = define(Definition{
		Type: "alert.notifications.read", SchemaVersion: 1,
		Description: "A user marked notifications read.", Payload: NotificationsReadPayload{},
	})
	alertRuleSaved = define(Definition{
		Type: "alert.rule.saved", SchemaVersion: 1,
		Description: "A user chose which signals to hear about.", Payload: UserPayload{},
	})
	alertRuleRemoved = define(Definition{
		Type: "alert.rule.removed", SchemaVersion: 1,
		Description: "A user stopped the alerts.", Payload: UserPayload{},
	})
	telegramLinkRequested = define(Definition{
		Type: "alert.telegram.link_requested", SchemaVersion: 1,
		Description: "A user asked for a code to link a Telegram chat.", Payload: UserPayload{},
	})
	telegramLinked = define(Definition{
		Type: "alert.telegram.linked", SchemaVersion: 1,
		Description: "A Telegram chat was linked to a user.", Payload: UserPayload{},
	})
	telegramUnlinked = define(Definition{
		Type: "alert.telegram.unlinked", SchemaVersion: 1,
		Description: "The Telegram chat of a user was unlinked, by the user or because the bot was blocked.", Payload: UserPayload{},
	})
)

// NewSignalDetected reports a setup found in the scanned session.
func NewSignalDetected(tenantID uuid.UUID, uri string, payload SignalPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(signalDetected, tenantID, uri, origin, at, payload)
}

// NewSignalConfirmed reports the confirmation of a setup in the scanned session.
func NewSignalConfirmed(tenantID uuid.UUID, uri string, payload SignalPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(signalConfirmed, tenantID, uri, origin, at, payload)
}

// NewSwingScanned reports new ideas of swing trades.
func NewSwingScanned(tenantID uuid.UUID, payload SwingScannedPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(swingScanned, tenantID, urn.Prefix+"swing_scan:"+payload.Session, origin, at, payload)
}

// NewSignalPreviewed reports a setup of the session before its close.
func NewSignalPreviewed(tenantID uuid.UUID, payload SignalPreviewPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(signalPreviewed, tenantID, urn.New("notification", payload.NotificationID), origin, at, payload)
}

// NewNotificationCreated reports a notification to send to Telegram.
func NewNotificationCreated(tenantID, id, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newEvent(notificationCreated, tenantID, urn.New("notification", id), origin, at,
		NotificationPayload{NotificationID: id, UserID: userID})
}

// NewNotificationsRead reports notifications marked read.
func NewNotificationsRead(tenantID, userID uuid.UUID, count int, origin Origin, at time.Time) (Event, error) {
	return newEvent(notificationsRead, tenantID, urn.New("user", userID), origin, at, NotificationsReadPayload{UserID: userID, Count: count})
}

// NewAlertRuleSaved reports a new or changed alert rule.
func NewAlertRuleSaved(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(alertRuleSaved, tenantID, userID, origin, at)
}

// NewAlertRuleRemoved reports a removed alert rule.
func NewAlertRuleRemoved(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(alertRuleRemoved, tenantID, userID, origin, at)
}

// NewTelegramLinkRequested reports a new linking code.
func NewTelegramLinkRequested(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(telegramLinkRequested, tenantID, userID, origin, at)
}

// NewTelegramLinked reports a linked chat.
func NewTelegramLinked(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(telegramLinked, tenantID, userID, origin, at)
}

// NewTelegramUnlinked reports an unlinked chat.
func NewTelegramUnlinked(tenantID, userID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newUserEvent(telegramUnlinked, tenantID, userID, origin, at)
}
