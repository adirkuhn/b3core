package events

import (
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// WatchPayload identifies a share on a watchlist, or an entry of a structure on it.
type WatchPayload struct {
	UserID    uuid.UUID `json:"user_id" doc:"The user"`
	Ticker    string    `json:"ticker" doc:"Ticker of the share"`
	Structure string    `json:"structure,omitempty" doc:"The structure of an entry"`
}

// SessionPayload names a session.
type SessionPayload struct {
	Date string `json:"date" doc:"The session, as YYYY-MM-DD"`
}

// WatchCheckedPayload counts what the check of the watchlists found.
type WatchCheckedPayload struct {
	Date          string `json:"date" doc:"The session, as YYYY-MM-DD"`
	Notifications int    `json:"notifications" doc:"Notifications added in the tenant"`
}

// TypeSessionAnalysed is the type the watchlists consume.
const TypeSessionAnalysed = "market.session.analysed"

var (
	sessionAnalysed = define(Definition{
		Type: TypeSessionAnalysed, SchemaVersion: 1,
		Description: "The signals and the ideas of a session are ready, so the watchlists can be checked.", Payload: SessionPayload{},
	})
	watchChecked = define(Definition{
		Type: "watch.session.checked", SchemaVersion: 1,
		Description: "The watchlists of a tenant were checked against a session.", Payload: WatchCheckedPayload{},
	})
	quotesChecked = define(Definition{
		Type: "watch.quotes.checked", SchemaVersion: 1,
		Description: "The entries that a tenant follows were priced from the delayed quotes of B3 during the session.", Payload: WatchCheckedPayload{},
	})
	journalChecked = define(Definition{
		Type: "journal.session.checked", SchemaVersion: 1,
		Description: "The open trades of a tenant were checked against a session: plans, rolls and meshes.", Payload: WatchCheckedPayload{},
	})
	watchItemSaved = define(Definition{
		Type: "watch.item.saved", SchemaVersion: 1,
		Description: "A user added a share to the watchlist or changed its prices.", Payload: WatchPayload{},
	})
	watchItemRemoved = define(Definition{
		Type: "watch.item.removed", SchemaVersion: 1,
		Description: "A user took a share and its entries off the watchlist.", Payload: WatchPayload{},
	})
	watchEntrySaved = define(Definition{
		Type: "watch.entry.saved", SchemaVersion: 1,
		Description: "A user set the entry of a structure on a watched share.", Payload: WatchPayload{},
	})
	watchEntryRemoved = define(Definition{
		Type: "watch.entry.removed", SchemaVersion: 1,
		Description: "A user stopped following a structure on a watched share.", Payload: WatchPayload{},
	})
)

func watchURI(p WatchPayload) string {
	uri := urn.New("user", p.UserID) + ":watch:" + p.Ticker
	if p.Structure != "" {
		uri += ":" + p.Structure
	}
	return uri
}

// NewWatchItemSaved reports a share added or changed.
func NewWatchItemSaved(tenantID uuid.UUID, p WatchPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(watchItemSaved, tenantID, watchURI(p), origin, at, p)
}

// NewWatchItemRemoved reports a share taken off.
func NewWatchItemRemoved(tenantID uuid.UUID, p WatchPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(watchItemRemoved, tenantID, watchURI(p), origin, at, p)
}

// NewWatchEntrySaved reports an entry set.
func NewWatchEntrySaved(tenantID uuid.UUID, p WatchPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(watchEntrySaved, tenantID, watchURI(p), origin, at, p)
}

// NewWatchEntryRemoved reports an entry removed.
func NewWatchEntryRemoved(tenantID uuid.UUID, p WatchPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(watchEntryRemoved, tenantID, watchURI(p), origin, at, p)
}

// NewSessionAnalysed reports that a session can be checked.
func NewSessionAnalysed(tenantID uuid.UUID, date time.Time, origin Origin, at time.Time) (Event, error) {
	return newEvent(sessionAnalysed, tenantID, sessionURI(date), origin, at, SessionPayload{Date: date.Format(time.DateOnly)})
}

// NewWatchChecked reports the check of the watchlists of a tenant.
func NewWatchChecked(tenantID uuid.UUID, date time.Time, notifications int, origin Origin, at time.Time) (Event, error) {
	return newEvent(watchChecked, tenantID, sessionURI(date), origin, at,
		WatchCheckedPayload{Date: date.Format(time.DateOnly), Notifications: notifications})
}

// NewJournalChecked reports that the open trades of a tenant were checked.
func NewJournalChecked(tenantID uuid.UUID, date time.Time, notifications int, origin Origin, at time.Time) (Event, error) {
	return newEvent(journalChecked, tenantID, sessionURI(date), origin, at,
		WatchCheckedPayload{Date: date.Format(time.DateOnly), Notifications: notifications})
}

// NewQuotesChecked reports that the entries of a tenant were priced from the
// delayed quotes of a session.
func NewQuotesChecked(tenantID uuid.UUID, date time.Time, notifications int, origin Origin, at time.Time) (Event, error) {
	return newEvent(quotesChecked, tenantID, sessionURI(date), origin, at,
		WatchCheckedPayload{Date: date.Format(time.DateOnly), Notifications: notifications})
}
