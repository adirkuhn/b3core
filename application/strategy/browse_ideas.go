package strategy

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// BrowseIdeas lists what the engine suggests after the latest session for
// every asset with options. The ideas belong to no tenant, like scenarios.
type BrowseIdeas struct {
	transactor application.Transactor
	scenarios  strategy.Scenarios
}

// NewBrowseIdeas wires the use case.
func NewBrowseIdeas(transactor application.Transactor, scenarios strategy.Scenarios) *BrowseIdeas {
	return &BrowseIdeas{transactor, scenarios}
}

// Execute returns one page of the ideas and how many match the filter.
func (uc *BrowseIdeas) Execute(ctx context.Context, f strategy.IdeaFilter) ([]strategy.Scenario, int, error) {
	var found []strategy.Scenario
	var total int
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		found, total, err = uc.scenarios.Latest(ctx, f)
		return err
	})
	return found, total, err
}
