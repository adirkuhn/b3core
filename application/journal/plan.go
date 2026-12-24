package journal

import (
	"context"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/journal"
)

// PlanTradeInput names the trade and its plan.
type PlanTradeInput struct {
	User    identity.Identity
	TradeID uuid.UUID
	Plan    journal.PlanInput
	Origin  events.Origin
}

// PlanTrade sets the stop, the target and the point to manage an open trade.
type PlanTrade struct {
	store Store
	bars  Bars
}

// NewPlanTrade wires the use case.
func NewPlanTrade(store Store, bars Bars) *PlanTrade { return &PlanTrade{store, bars} }

// Execute returns an error of the journal package for an invalid plan, an
// unknown trade or a closed one.
func (uc *PlanTrade) Execute(ctx context.Context, in PlanTradeInput) (journal.Trade, error) {
	var trade journal.Trade
	err := uc.store.Transactor.WithTenant(ctx, in.User.TenantID, func(ctx context.Context) (err error) {
		if trade, err = uc.store.Trades.FindForUpdate(ctx, in.User.UserID, in.TradeID); err != nil {
			return err
		}
		now := uc.store.Clock.Now()
		bars, err := uc.bars.Bars(ctx, trade.Underlying, calendar.Today(now), 1)
		if err != nil {
			return err
		}
		var close float64
		if len(bars) > 0 {
			close = bars[len(bars)-1].Close
		}
		if err := trade.SetPlan(in.Plan, close, now); err != nil {
			return err
		}
		if err := uc.store.Trades.SavePlan(ctx, trade); err != nil {
			return err
		}
		event, err := events.NewTradePlanned(in.User.TenantID, payloadOf(trade), in.Origin, now)
		if err != nil {
			return err
		}
		return uc.store.Recorder.Record(ctx, event)
	})
	return trade, err
}
