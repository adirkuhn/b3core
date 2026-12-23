package journal

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/journal"
)

// AdjustTradeInput names the trade and its corrected entry.
type AdjustTradeInput struct {
	User       identity.Identity
	TradeID    uuid.UUID
	Adjustment journal.Adjustment
	Origin     events.Origin
}

// AdjustTrade corrects the quantities, prices, day or notes of an open trade.
type AdjustTrade struct{ store Store }

// NewAdjustTrade wires the use case.
func NewAdjustTrade(store Store) *AdjustTrade { return &AdjustTrade{store} }

// Execute returns an error of the journal package when that is not possible.
func (uc *AdjustTrade) Execute(ctx context.Context, input AdjustTradeInput) (journal.Trade, error) {
	return uc.store.change(ctx, input.User, input.TradeID, func(t *journal.Trade, today time.Time) ([]events.Event, error) {
		if err := t.Adjust(input.Adjustment, today); err != nil {
			return nil, err
		}
		e, err := events.NewTradeAdjusted(input.User.TenantID, payloadOf(*t), input.Origin, uc.store.Clock.Now())
		return []events.Event{e}, err
	})
}

// CloseLegInput names the leg and its exit.
type CloseLegInput struct {
	User     identity.Identity
	TradeID  uuid.UUID
	Position int
	Exit     journal.LegExit
	// Reason closes the trade when the leg is the last open one.
	Reason journal.Reason
	Origin events.Origin
}

// CloseLeg records the exit of a leg, and the end of the trade with its last leg.
type CloseLeg struct{ store Store }

// NewCloseLeg wires the use case.
func NewCloseLeg(store Store) *CloseLeg { return &CloseLeg{store} }

// Execute returns an error of the journal package when that is not possible.
func (uc *CloseLeg) Execute(ctx context.Context, input CloseLegInput) (journal.Trade, error) {
	return uc.store.change(ctx, input.User, input.TradeID, func(t *journal.Trade, today time.Time) ([]events.Event, error) {
		closed, err := t.CloseLeg(input.Position, input.Exit, input.Reason, today)
		if err != nil {
			return nil, err
		}
		now := uc.store.Clock.Now()
		leg, err := events.NewTradeLegClosed(input.User.TenantID, legPayloadOf(*t, input.Position), input.Origin, now)
		if err != nil || !closed {
			return []events.Event{leg}, err
		}
		trade, err := events.NewTradeClosed(input.User.TenantID, payloadOf(*t), input.Origin, now)
		return []events.Event{leg, trade}, err
	})
}

// ReopenLegInput names the leg whose exit is undone.
type ReopenLegInput struct {
	User     identity.Identity
	TradeID  uuid.UUID
	Position int
	Origin   events.Origin
}

// ReopenLeg undoes the exit of a leg, which reopens its trade.
type ReopenLeg struct{ store Store }

// NewReopenLeg wires the use case.
func NewReopenLeg(store Store) *ReopenLeg { return &ReopenLeg{store} }

// Execute returns an error of the journal package when that is not possible.
func (uc *ReopenLeg) Execute(ctx context.Context, input ReopenLegInput) (journal.Trade, error) {
	return uc.store.change(ctx, input.User, input.TradeID, func(t *journal.Trade, _ time.Time) ([]events.Event, error) {
		if err := t.ReopenLeg(input.Position); err != nil {
			return nil, err
		}
		e, err := events.NewTradeLegReopened(input.User.TenantID, legPayloadOf(*t, input.Position), input.Origin, uc.store.Clock.Now())
		return []events.Event{e}, err
	})
}

// change locks a trade, applies fn, saves the trade and records the events
// of fn in one transaction.
func (s Store) change(ctx context.Context, user identity.Identity, id uuid.UUID,
	fn func(t *journal.Trade, today time.Time) ([]events.Event, error)) (journal.Trade, error) {
	var trade journal.Trade
	err := s.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		if trade, err = s.Trades.FindForUpdate(ctx, user.UserID, id); err != nil {
			return err
		}
		recorded, err := fn(&trade, calendar.Today(s.Clock.Now()))
		if err != nil {
			return err
		}
		if err := s.Trades.Save(ctx, trade); err != nil {
			return err
		}
		for _, e := range recorded {
			if err := s.Recorder.Record(ctx, e); err != nil {
				return err
			}
		}
		return nil
	})
	return trade, err
}

func legPayloadOf(t journal.Trade, position int) events.TradeLegPayload {
	return events.TradeLegPayload{TradeID: t.ID, SuggestionID: t.SuggestionID, Position: position}
}
