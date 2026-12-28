package strategy

import (
	"strings"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// CustomStrategyInput is what an admin builds or changes.
type CustomStrategyInput struct {
	Name        string
	Description string
	Enabled     bool
	Template    strategy.Template
	Origin      events.Origin
}

func (in CustomStrategyInput) apply(c strategy.CustomStrategy) strategy.CustomStrategy {
	c.Name, c.Description, c.Enabled, c.Template = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description), in.Enabled, in.Template
	return c
}

func customPayload(c strategy.CustomStrategy) events.CustomStrategyPayload {
	return events.CustomStrategyPayload{ID: c.ID, Structure: string(c.Key), Enabled: c.Enabled, Legs: len(c.Template.Legs)}
}
