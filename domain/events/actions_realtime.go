package events

import (
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// RealtimeBarsPayload counts a push of bars from the MetaTrader 5 of a user.
// It names no price: the bars come from the broker of the user.
type RealtimeBarsPayload struct {
	UserID        uuid.UUID `json:"user_id" doc:"The user"`
	KeyID         uuid.UUID `json:"key_id" doc:"The API key that sent them"`
	Bars          int       `json:"bars" doc:"Bars stored"`
	Ignored       int       `json:"ignored" doc:"Bars of shares outside the watchlist, left out"`
	Latest        string    `json:"latest" doc:"Start of the newest bar, RFC 3339"`
	Notifications int       `json:"notifications" doc:"Notifications of the watchlist that the bars led to"`
}

var realtimeBarsReceived = define(Definition{
	Type: "realtime.bars.received", SchemaVersion: 1,
	Description: "The MetaTrader 5 of a user sent 5-minute bars of shares of the watchlist.", Payload: RealtimeBarsPayload{},
})

// NewRealtimeBarsReceived reports a push of bars.
func NewRealtimeBarsReceived(tenantID uuid.UUID, p RealtimeBarsPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(realtimeBarsReceived, tenantID, urn.New("user", p.UserID), origin, at, p)
}

// RealtimeQuotesPayload counts a push of quotes from the Profit of a user. It
// names no price: the quotes come under the licence of the user.
type RealtimeQuotesPayload struct {
	UserID  uuid.UUID `json:"user_id" doc:"The user"`
	KeyID   uuid.UUID `json:"key_id" doc:"The API key that sent them"`
	Source  string    `json:"source" doc:"Where the quotes come from, such as profit"`
	Quotes  int       `json:"quotes" doc:"Quotes stored"`
	Ignored int       `json:"ignored" doc:"Quotes of tickers the user does not follow, left out"`
	Latest  string    `json:"latest" doc:"Time of the newest quote, RFC 3339"`
}

// TypeRealtimeQuotesReceived is the type of the event of a push of quotes.
const TypeRealtimeQuotesReceived = "realtime.quotes.received"

var realtimeQuotesReceived = define(Definition{
	Type: TypeRealtimeQuotesReceived, SchemaVersion: 1,
	Description: "The Profit of a user sent quotes of shares and options it follows.", Payload: RealtimeQuotesPayload{},
})

// NewRealtimeQuotesReceived reports a push of quotes.
func NewRealtimeQuotesReceived(tenantID uuid.UUID, p RealtimeQuotesPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(realtimeQuotesReceived, tenantID, urn.New("user", p.UserID), origin, at, p)
}
