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

// Marks reads the last closes of what the open legs hold.
type Marks interface {
	// LastCloses leaves out the contracts without a close.
	LastCloses(ctx context.Context, contracts []journal.Contract) (map[journal.Contract]journal.Mark, error)
}

// Marked is a trade with the last closes of its open legs.
type Marked struct {
	journal.Trade
	Marks map[journal.Contract]journal.Mark
}

// Browse reads the journal of a user.
type Browse struct {
	transactor application.Transactor
	trades     journal.Trades
	marks      Marks
}

// NewBrowse wires the use case.
func NewBrowse(transactor application.Transactor, trades journal.Trades, marks Marks) *Browse {
	return &Browse{transactor, trades, marks}
}

// List returns a page of trades.
func (uc *Browse) List(ctx context.Context, user identity.Identity, filter journal.Filter) (found []Marked, err error) {
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		trades, err := uc.trades.List(ctx, user.UserID, filter)
		if err != nil {
			return err
		}
		found, err = uc.mark(ctx, trades)
		return err
	})
	return found, err
}

// Find returns one trade or ErrNotFound.
func (uc *Browse) Find(ctx context.Context, user identity.Identity, id uuid.UUID) (found Marked, err error) {
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		trade, err := uc.trades.Find(ctx, user.UserID, id)
		if err != nil {
			return err
		}
		marked, err := uc.mark(ctx, []journal.Trade{trade})
		if err == nil {
			found = marked[0]
		}
		return err
	})
	return found, err
}

// mark reads the closes of all the open legs at once.
func (uc *Browse) mark(ctx context.Context, trades []journal.Trade) ([]Marked, error) {
	var contracts []journal.Contract
	for _, t := range trades {
		contracts = append(contracts, t.Contracts()...)
	}
	marks := map[journal.Contract]journal.Mark{}
	if len(contracts) > 0 {
		var err error
		if marks, err = uc.marks.LastCloses(ctx, contracts); err != nil {
			return nil, err
		}
	}
	out := make([]Marked, len(trades))
	for i, t := range trades {
		mine := map[journal.Contract]journal.Mark{}
		for _, c := range t.Contracts() {
			if m, ok := marks[c]; ok {
				mine[c] = m
			}
		}
		out[i] = Marked{Trade: t, Marks: mine}
	}
	return out, nil
}

// Summary sums up the decisions and closed trades.
func (uc *Browse) Summary(ctx context.Context, user identity.Identity) (found journal.Summary, err error) {
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		found, err = uc.trades.Summary(ctx, user.UserID)
		return err
	})
	return found, err
}
