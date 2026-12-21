package events

import (
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// SuggestionPayload identifies a suggestion.
type SuggestionPayload struct {
	SuggestionID uuid.UUID `json:"suggestion_id" doc:"The suggestion"`
	Underlying   string    `json:"underlying" doc:"Ticker of the share"`
	Structure    string    `json:"structure" doc:"Kind of position, such as bull_call_spread"`
}

// TradePayload identifies a trade.
type TradePayload struct {
	TradeID      uuid.UUID `json:"trade_id" doc:"The trade"`
	SuggestionID uuid.UUID `json:"suggestion_id" doc:"The suggestion that was executed"`
}

// ScenariosPayload summarises an update.
type ScenariosPayload struct {
	Created int `json:"created" doc:"Number of new scenarios"`
	Settled int `json:"settled" doc:"Number of scenarios that expired"`
}

var (
	suggestionCreated = define(Definition{
		Type: "strategy.suggestion.created", SchemaVersion: 1,
		Description: "The engine suggested a position to a user, or a user saved one built by hand.", Payload: SuggestionPayload{},
	})
	suggestionIgnored = define(Definition{
		Type: "strategy.suggestion.ignored", SchemaVersion: 1,
		Description: "A user decided not to execute a suggestion.", Payload: SuggestionPayload{},
	})
	scenariosUpdated = define(Definition{
		Type: "strategy.scenarios.updated", SchemaVersion: 1,
		Description: "Past scenarios were created or settled.", Payload: ScenariosPayload{},
	})
	tradeOpened = define(Definition{
		Type: "journal.trade.opened", SchemaVersion: 1,
		Description: "A user executed a suggestion.", Payload: TradePayload{},
	})
	tradeClosed = define(Definition{
		Type: "journal.trade.closed", SchemaVersion: 1,
		Description: "A user closed a trade.", Payload: TradePayload{},
	})
)

// NewSuggestionCreated reports a new suggestion.
func NewSuggestionCreated(tenantID uuid.UUID, p SuggestionPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(suggestionCreated, tenantID, urn.New("suggestion", p.SuggestionID), origin, at, p)
}

// NewSuggestionIgnored reports that a user passed on a suggestion.
func NewSuggestionIgnored(tenantID uuid.UUID, p SuggestionPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(suggestionIgnored, tenantID, urn.New("suggestion", p.SuggestionID), origin, at, p)
}

// NewScenariosUpdated reports the work of the scenarios job.
func NewScenariosUpdated(tenantID uuid.UUID, date time.Time, p ScenariosPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(scenariosUpdated, tenantID, sessionURI(date), origin, at, p)
}

// NewTradeOpened reports a new trade.
func NewTradeOpened(tenantID uuid.UUID, p TradePayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(tradeOpened, tenantID, urn.New("trade", p.TradeID), origin, at, p)
}

// NewTradeClosed reports the end of a trade.
func NewTradeClosed(tenantID uuid.UUID, p TradePayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(tradeClosed, tenantID, urn.New("trade", p.TradeID), origin, at, p)
}
