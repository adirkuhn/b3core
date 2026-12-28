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

// TradeLegPayload identifies a leg of a trade.
type TradeLegPayload struct {
	TradeID      uuid.UUID `json:"trade_id" doc:"The trade"`
	SuggestionID uuid.UUID `json:"suggestion_id" doc:"The suggestion that was executed"`
	Position     int       `json:"position" doc:"The leg, counted from one in the order of the suggestion"`
}

// ScenariosPayload summarises an update.
type ScenariosPayload struct {
	Created int `json:"created" doc:"Number of new scenarios"`
	Settled int `json:"settled" doc:"Number of scenarios that expired"`
	// Rejected counts the structures left out, such as bull_put_spread:no_strikes.
	Rejected map[string]int `json:"rejected,omitempty" doc:"Structures that fit a situation but were left out, counted by structure and reason (no_expiry, not_at_level, no_strikes, implausible, target_in_valley)"`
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
		Description: "A user closed a trade, or the last open leg of a trade.", Payload: TradePayload{},
	})
	tradeAdjusted = define(Definition{
		Type: "journal.trade.adjusted", SchemaVersion: 1,
		Description: "A user corrected the quantities, prices, day or notes of an open trade.", Payload: TradePayload{},
	})
	tradeLegClosed = define(Definition{
		Type: "journal.trade.leg_closed", SchemaVersion: 1,
		Description: "A user closed a leg of a trade, at a price or as expired worthless.", Payload: TradeLegPayload{},
	})
	tradePlanned = define(Definition{
		Type: "journal.trade.planned", SchemaVersion: 1,
		Description: "A user set or changed the stop, the target or the point to manage an open trade.", Payload: TradePayload{},
	})
	tradeLegReopened = define(Definition{
		Type: "journal.trade.leg_reopened", SchemaVersion: 1,
		Description: "A user undid the exit of a leg, which reopens its trade.", Payload: TradeLegPayload{},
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

// NewTradePlanned reports a new plan of a trade.
func NewTradePlanned(tenantID uuid.UUID, p TradePayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(tradePlanned, tenantID, urn.New("trade", p.TradeID), origin, at, p)
}

// NewTradeAdjusted reports a corrected entry.
func NewTradeAdjusted(tenantID uuid.UUID, p TradePayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(tradeAdjusted, tenantID, urn.New("trade", p.TradeID), origin, at, p)
}

// NewTradeLegClosed reports the exit of a leg.
func NewTradeLegClosed(tenantID uuid.UUID, p TradeLegPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(tradeLegClosed, tenantID, urn.New("trade", p.TradeID), origin, at, p)
}

// NewTradeLegReopened reports an undone exit.
func NewTradeLegReopened(tenantID uuid.UUID, p TradeLegPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(tradeLegReopened, tenantID, urn.New("trade", p.TradeID), origin, at, p)
}

// StrategyConfigPayload tells what an admin chose for a strategy of the
// engine.
type StrategyConfigPayload struct {
	Structure  string   `json:"structure" doc:"The strategy, such as short_strangle"`
	Enabled    bool     `json:"enabled" doc:"Whether the engine suggests it"`
	Parameters []string `json:"parameters,omitempty" doc:"The keys of the parameters set apart from their defaults"`
}

var (
	strategyConfigChanged = define(Definition{
		Type: "strategy.config.changed", SchemaVersion: 1,
		Description: "A platform admin turned a strategy of the engine on or off, or tuned its parameters.", Payload: StrategyConfigPayload{},
	})
	strategyConfigReset = define(Definition{
		Type: "strategy.config.reset", SchemaVersion: 1,
		Description: "A platform admin brought a strategy of the engine back to its defaults.", Payload: StrategyConfigPayload{},
	})
)

// StrategyURI names a strategy of the engine.
func StrategyURI(structure string) string { return urn.Prefix + "strategy:" + structure }

// NewStrategyConfigChanged reports a new configuration of a strategy.
func NewStrategyConfigChanged(tenantID uuid.UUID, p StrategyConfigPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(strategyConfigChanged, tenantID, StrategyURI(p.Structure), origin, at, p)
}

// NewStrategyConfigReset reports that a strategy is back to its defaults.
func NewStrategyConfigReset(tenantID uuid.UUID, p StrategyConfigPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(strategyConfigReset, tenantID, StrategyURI(p.Structure), origin, at, p)
}

// CustomStrategyPayload tells a strategy a platform admin built. Its legs,
// name and description stay in the catalog: the event names it.
type CustomStrategyPayload struct {
	ID        uuid.UUID `json:"id" doc:"The custom strategy"`
	Structure string    `json:"structure" doc:"Its key in the ideas, such as custom_abcdefgh"`
	Enabled   bool      `json:"enabled" doc:"Whether the engine suggests it"`
	Legs      int       `json:"legs" doc:"How many legs its template has"`
}

var (
	customStrategyCreated = define(Definition{
		Type: "strategy.custom.created", SchemaVersion: 1,
		Description: "A platform admin built a strategy from leg templates.", Payload: CustomStrategyPayload{},
	})
	customStrategyChanged = define(Definition{
		Type: "strategy.custom.changed", SchemaVersion: 1,
		Description: "A platform admin changed a strategy they built.", Payload: CustomStrategyPayload{},
	})
	customStrategyDeleted = define(Definition{
		Type: "strategy.custom.deleted", SchemaVersion: 1,
		Description: "A platform admin deleted a strategy they built. Ideas already saved keep their legs.", Payload: CustomStrategyPayload{},
	})
)

// CustomStrategyURI names a strategy a platform admin built.
func CustomStrategyURI(id uuid.UUID) string { return urn.Prefix + "strategy:custom:" + id.String() }

// NewCustomStrategyCreated reports a new custom strategy.
func NewCustomStrategyCreated(tenantID uuid.UUID, p CustomStrategyPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(customStrategyCreated, tenantID, CustomStrategyURI(p.ID), origin, at, p)
}

// NewCustomStrategyChanged reports a change of a custom strategy.
func NewCustomStrategyChanged(tenantID uuid.UUID, p CustomStrategyPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(customStrategyChanged, tenantID, CustomStrategyURI(p.ID), origin, at, p)
}

// NewCustomStrategyDeleted reports that a custom strategy is gone.
func NewCustomStrategyDeleted(tenantID uuid.UUID, p CustomStrategyPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(customStrategyDeleted, tenantID, CustomStrategyURI(p.ID), origin, at, p)
}
