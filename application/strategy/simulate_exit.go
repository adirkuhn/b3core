package strategy

import (
	"context"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// SimulateExitInput is a position as it was priced, and the day to leave it.
type SimulateExitInput struct {
	User      identity.Identity
	Structure strategy.Structure
	Legs      strategy.Position
	// Spot is the price of the share when the legs were priced, on From.
	Spot              float64
	From, Day, Expiry time.Time
}

// ExitSimulation is what leaving a position is worth on a day, at each price.
type ExitSimulation struct {
	// Days are those the exit may be simulated on.
	Days   []time.Time
	Points []strategy.ExitPoint
	// Unpriced are the positions of the legs without an implied volatility,
	// for which there are no points.
	Unpriced []int
}

// SimulateExit values a position before its expiry. It saves nothing.
type SimulateExit struct {
	transactor application.Transactor
	market     MarketData
	settings   RuleSource
}

// NewSimulateExit wires the use case.
func NewSimulateExit(transactor application.Transactor, market MarketData, settings RuleSource) *SimulateExit {
	return &SimulateExit{transactor, market, settings}
}

// Execute returns strategy.ErrInvalidExit for days out of order and
// strategy.ErrInvalidLegs for legs that cannot be valued.
func (uc *SimulateExit) Execute(ctx context.Context, input SimulateExitInput) (ExitSimulation, error) {
	exit := strategy.Exit{Legs: input.Legs, Spot: input.Spot, From: input.From, Day: input.Day, Expiry: input.Expiry}
	if err := exit.Validate(); err != nil {
		return ExitSimulation{}, err
	}
	rules, err := uc.settings.Rules(ctx, uc.transactor)
	if err != nil {
		return ExitSimulation{}, fmt.Errorf("simulate exit: settings: %w", err)
	}
	err = uc.transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) error {
		rate, err := uc.market.RateOn(ctx, input.From)
		exit.Selic = rate.Selic
		return err
	})
	if err != nil {
		return ExitSimulation{}, fmt.Errorf("simulate exit: rate: %w", err)
	}
	exit.Charges = rules.Fees.For(input.Structure)
	points, unpriced := exit.Simulate()
	return ExitSimulation{Days: exit.Days(), Points: points, Unpriced: unpriced}, nil
}
