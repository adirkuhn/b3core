package strategy

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// PreviewInput is a template tried on the last session of an asset.
type PreviewInput struct {
	User     identity.Identity
	Ticker   string
	Template strategy.Template
}

// Preview is what a template gives on an asset: ideas, or why it gives none.
type Preview struct {
	Key strategy.Key
	// Date is the session whose prices were used.
	Date  time.Time
	Ideas []strategy.Idea
	// Reasons tell why the template gave no idea on the asset.
	Reasons []strategy.Reason
	// Called tells whether the regime, volatility, direction and results
	// asked by the template are those of the asset; it is false too when no
	// expiry of the asset can be priced.
	Called bool
}

// PreviewCustomStrategy builds a template on an asset without saving it, so
// that an admin sees what it would suggest before saving.
type PreviewCustomStrategy struct {
	transactor application.Transactor
	analyser   Analyser
	market     MarketData
	rules      RuleSource
	clock      application.Clock
	ratings    Ratings
}

// NewPreviewCustomStrategy wires the use case. Ratings may be nil.
func NewPreviewCustomStrategy(transactor application.Transactor, analyser Analyser, market MarketData, rules RuleSource,
	clock application.Clock, ratings Ratings) *PreviewCustomStrategy {
	return &PreviewCustomStrategy{transactor, analyser, market, rules, clock, ratings}
}

// previewKey names the template while it is tried.
var previewKey = strategy.NewCustomKey(uuid.Nil)

// Execute returns strategy.ErrInvalidCustom for a bad template and
// market.ErrOutdatedPrices without a recent session.
func (uc *PreviewCustomStrategy) Execute(ctx context.Context, input PreviewInput) (Preview, error) {
	c := strategy.CustomStrategy{Key: previewKey, Name: "Preview", Enabled: true, Template: input.Template}
	if err := c.Check(); err != nil {
		return Preview{}, err
	}
	analysis, err := uc.analyser.Execute(ctx, input.Ticker, calendar.Today(uc.clock.Now()))
	if err != nil {
		return Preview{}, err
	}
	if analysis.Outdated {
		return Preview{}, market.ErrOutdatedPrices
	}
	rules, err := uc.rules.Rules(ctx, uc.transactor)
	if err != nil {
		return Preview{}, err
	}
	quality, err := qualityOf(ctx, uc.ratings, input.User, analysis.Ticker)
	if err != nil {
		return Preview{}, err
	}
	rules = alone(rules, c)
	var ideas []strategy.Idea
	var rejected []strategy.Rejection
	err = uc.transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) (err error) {
		ideas, rejected, err = consider(ctx, uc.market, analysis, rules, quality)
		return err
	})
	if err != nil {
		return Preview{}, err
	}
	p := Preview{Date: analysis.Date, Ideas: []strategy.Idea{}, Reasons: []strategy.Reason{}}
	if analysis.Chart != nil {
		p.Key = keyOf(analysis, previewKey)
	}
	for _, idea := range ideas {
		if idea.Structure == previewKey {
			p.Ideas = append(p.Ideas, idea)
		}
	}
	for _, r := range rejected {
		switch r.Structure {
		case previewKey:
			p.Called = true
			p.Reasons = append(p.Reasons, r.Reason)
		case "":
			// No expiry of the asset can be priced: nothing is built.
			p.Reasons = append(p.Reasons, r.Reason)
		}
	}
	p.Called = p.Called || len(p.Ideas) > 0
	return p, nil
}

// alone turns off every other strategy, so that only the template is built.
func alone(rules strategy.Rules, c strategy.CustomStrategy) strategy.Rules {
	rules.Strategies = map[strategy.Structure]strategy.Config{}
	for _, d := range strategy.Catalog() {
		rules.Strategies[d.Structure] = strategy.Config{Structure: d.Structure, Enabled: false}
	}
	rules.Customs = []strategy.CustomStrategy{c}
	return rules
}
