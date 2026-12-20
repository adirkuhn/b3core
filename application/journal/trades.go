// Package journal contains the use cases of the trade journal.
package journal

import (
	"context"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// Store groups what the use cases need to change trades.
type Store struct {
	Transactor  application.Transactor
	Suggestions strategy.Suggestions
	Trades      journal.Trades
	Recorder    events.Recorder
	Clock       application.Clock
}

// OpenTradeInput names the suggestion and what the user did.
type OpenTradeInput struct {
	User         identity.Identity
	SuggestionID uuid.UUID
	Entry        journal.Entry
	Origin       events.Origin
}

// OpenTrade records that the user executed a suggestion.
type OpenTrade struct{ store Store }

// NewOpenTrade wires the use case.
func NewOpenTrade(store Store) *OpenTrade { return &OpenTrade{store} }

// Execute returns an error of the journal for invalid entries, and of the
// strategy package when the suggestion is unknown or not open.
func (uc *OpenTrade) Execute(ctx context.Context, input OpenTradeInput) (journal.Trade, error) {
	var trade journal.Trade
	err := uc.store.Transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) error {
		s, err := uc.store.Suggestions.Find(ctx, input.User.UserID, input.SuggestionID)
		if err != nil {
			return err
		}
		now := uc.store.Clock.Now()
		if trade, err = journal.OpenTrade(s, input.Entry, calendar.Today(now), now); err != nil {
			return err
		}
		if err := uc.store.Suggestions.Decide(ctx, input.User.UserID, s.ID, strategy.Executed); err != nil {
			return err
		}
		if err := uc.store.Trades.Add(ctx, input.User.TenantID, trade); err != nil {
			return err
		}
		event, err := events.NewTradeOpened(input.User.TenantID, payloadOf(trade), input.Origin, now)
		if err != nil {
			return err
		}
		return uc.store.Recorder.Record(ctx, event)
	})
	return trade, err
}

// CloseTradeInput names the trade and its end.
type CloseTradeInput struct {
	User    identity.Identity
	TradeID uuid.UUID
	Exit    journal.Exit
	Origin  events.Origin
}

// CloseTrade records the end of a trade.
type CloseTrade struct{ store Store }

// NewCloseTrade wires the use case.
func NewCloseTrade(store Store) *CloseTrade { return &CloseTrade{store} }

// Execute returns an error of the journal package when that is not possible.
func (uc *CloseTrade) Execute(ctx context.Context, input CloseTradeInput) (journal.Trade, error) {
	var trade journal.Trade
	err := uc.store.Transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) (err error) {
		if trade, err = uc.store.Trades.Find(ctx, input.User.UserID, input.TradeID); err != nil {
			return err
		}
		now := uc.store.Clock.Now()
		if err := trade.Close(input.Exit, calendar.Today(now)); err != nil {
			return err
		}
		if err := uc.store.Trades.SaveExit(ctx, trade); err != nil {
			return err
		}
		event, err := events.NewTradeClosed(input.User.TenantID, payloadOf(trade), input.Origin, now)
		if err != nil {
			return err
		}
		return uc.store.Recorder.Record(ctx, event)
	})
	return trade, err
}

func payloadOf(t journal.Trade) events.TradePayload {
	return events.TradePayload{TradeID: t.ID, SuggestionID: t.SuggestionID}
}

// Browse reads the journal of a user.
type Browse struct {
	transactor application.Transactor
	trades     journal.Trades
}

// NewBrowse wires the use case.
func NewBrowse(transactor application.Transactor, trades journal.Trades) *Browse {
	return &Browse{transactor, trades}
}

// List returns a page of trades.
func (uc *Browse) List(ctx context.Context, user identity.Identity, filter journal.Filter) (found []journal.Trade, err error) {
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		found, err = uc.trades.List(ctx, user.UserID, filter)
		return err
	})
	return found, err
}

// Find returns one trade or ErrNotFound.
func (uc *Browse) Find(ctx context.Context, user identity.Identity, id uuid.UUID) (found journal.Trade, err error) {
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		found, err = uc.trades.Find(ctx, user.UserID, id)
		return err
	})
	return found, err
}

// Summary sums up the decisions and closed trades.
func (uc *Browse) Summary(ctx context.Context, user identity.Identity) (found journal.Summary, err error) {
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		found, err = uc.trades.Summary(ctx, user.UserID)
		return err
	})
	return found, err
}
