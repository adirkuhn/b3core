package journal

import (
	"errors"
	"math"
	"time"

	"github.com/adirkuhn/b3core/domain/strategy"
)

var (
	// ErrInvalidPlan means a stop, a target or a price that is not usable.
	ErrInvalidPlan = errors.New("journal: invalid plan")
	// ErrStopRequired means a credit spread or an iron condor without a stop:
	// they are not managed, so they need one.
	ErrStopRequired = errors.New("journal: this structure needs a stop")
	// ErrNoManage means a point to manage a structure that is not managed.
	ErrNoManage = errors.New("journal: this structure is not managed")
)

// Limits of a plan.
const (
	maxPlanMoney = 1e9
	maxPlanPrice = MaxPrice
)

// Plan is how a user means to leave a trade. StopLoss and TakeProfit are
// the loss and the gain of the whole trade, in reais. ManageAt is a price of
// the share, and ManageFrom the close it was set at, which tells the side.
type Plan struct {
	StopLoss   *float64
	TakeProfit *float64
	ManageAt   *float64
	ManageFrom *float64
	UpdatedAt  time.Time
}

// PlanInput is what a user enters for a plan.
type PlanInput struct {
	StopLoss, TakeProfit, ManageAt *float64
}

// unmanaged tells the structures that are stopped, never managed.
func unmanaged(s strategy.Structure) bool {
	return s == strategy.BullPutSpread || s == strategy.BearCallSpread || s == strategy.IronCondor
}

func within(v *float64, highest float64) bool {
	return v == nil || *v > 0 && *v <= highest // false for NaN
}

// SetPlan replaces the plan of an open trade, or removes it when the input
// is empty. close is the latest close of the share.
func (t *Trade) SetPlan(in PlanInput, close float64, now time.Time) error {
	switch {
	case t.Exit != nil:
		return ErrClosed
	case !within(in.StopLoss, maxPlanMoney) || !within(in.TakeProfit, maxPlanMoney) || !within(in.ManageAt, maxPlanPrice):
		return ErrInvalidPlan
	case in.ManageAt != nil && (!(close > 0) || math.Abs(*in.ManageAt-close) < 1e-9):
		return ErrInvalidPlan
	case unmanaged(t.Structure) && in.StopLoss == nil:
		return ErrStopRequired
	case unmanaged(t.Structure) && in.ManageAt != nil:
		return ErrNoManage
	}
	if in.StopLoss == nil && in.TakeProfit == nil && in.ManageAt == nil {
		t.Plan = nil
		return nil
	}
	p := &Plan{StopLoss: in.StopLoss, TakeProfit: in.TakeProfit, ManageAt: in.ManageAt, UpdatedAt: now}
	if in.ManageAt != nil {
		p.ManageFrom = new(close)
	}
	t.Plan = p
	return nil
}
