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
