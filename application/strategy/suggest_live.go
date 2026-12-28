package strategy

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// MaxLiveIdeas is the most ideas a live preview returns.
const MaxLiveIdeas = 50

// LiveQuotes reads the fresh quotes of Profit of a share and its options,
// through the use case of the quotes.
type LiveQuotes interface {
	Underlying(ctx context.Context, user identity.Identity, share string) ([]realtime.Quote, error)
}

// LiveIdea is an idea built during the session, and where each leg's price
// came from, in the order of the legs.
type LiveIdea struct {
	strategy.Suggestion
	Priced []realtime.LegPrice
}

// LiveIdeas are the ideas of a share at the last price of Profit.
type LiveIdeas struct {
	Spot     float64
	QuotedAt time.Time
	Date     time.Time
	Items    []LiveIdea
}

// SuggestLive builds the ideas of a share with the engine and rules of
// Suggest, at the last price of Profit and the book it sent, and stores
// nothing.
type SuggestLive struct {
	transactor  application.Transactor
	analyser    Analyser
	market      MarketData
	suggestions strategy.Suggestions
	settings    RuleSource
	clock       application.Clock
	ratings     Ratings
	live        LiveQuotes
}

// NewSuggestLive wires the use case. Ratings may be nil.
func NewSuggestLive(transactor application.Transactor, analyser Analyser, market MarketData, suggestions strategy.Suggestions,
	settings RuleSource, clock application.Clock, ratings Ratings, live LiveQuotes) *SuggestLive {
	return &SuggestLive{transactor, analyser, market, suggestions, settings, clock, ratings, live}
}

// Execute returns realtime.ErrNoLiveQuote when Profit sent no fresh last
// price of the share. The probabilities are those of the mids; the legs, the
// cost and the payoff are at the book of Profit.
func (uc *SuggestLive) Execute(ctx context.Context, user identity.Identity, ticker string) (LiveIdeas, error) {
	now := uc.clock.Now()
	sent, err := uc.live.Underlying(ctx, user, ticker)
	if err != nil {
		return LiveIdeas{}, err
	}
	quotes := make(map[string]realtime.Quote, len(sent))
	for _, q := range sent {
		quotes[q.Ticker] = q
	}
	share, ok := quotes[ticker]
	if !ok || share.Last == nil || !share.Fresh(now) {
		return LiveIdeas{}, realtime.ErrNoLiveQuote
	}
	spot := *share.Last
	analysis, err := uc.analyser.Execute(ctx, ticker, calendar.Today(now))
	if err != nil {
		return LiveIdeas{}, err
	}
	if analysis.Outdated {
		return LiveIdeas{}, market.ErrOutdatedPrices
	}
	rules, err := uc.settings.Rules(ctx, uc.transactor)
	if err != nil {
		return LiveIdeas{}, err
	}
	quality, err := qualityOf(ctx, uc.ratings, user, analysis.Ticker)
	if err != nil {
		return LiveIdeas{}, err
	}
	out := LiveIdeas{Spot: spot, QuotedAt: share.QuotedAt, Date: analysis.Date}
	analysis.Close = spot
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		ideas, _, err := considerOn(ctx, uc.market, analysis, rules, quality, func(options []market.OptionQuote, selic float64) []market.OptionQuote {
			return realtime.LiveOptions(options, quotes, spot, selic, now)
		})
		if err != nil {
			return err
		}
		for _, idea := range ideas {
			legs, priced := realtime.Reprice(idea.Legs, quotes, spot, now)
			idea.Legs = legs
			key := keyOf(analysis, idea.Structure)
			histories, err := uc.suggestions.Histories(ctx, user.UserID, key)
			if err != nil {
				return err
			}
			// The ID only sorts the preview; it is never stored or shown.
			s := strategy.Suggestion{ID: uuid.New(), UserID: user.UserID, Key: key, Date: analysis.Date, Idea: idea,
				History: strategy.ChooseHistory(histories), Outlook: outlookOf(analysis, idea), Status: strategy.Open, CreatedAt: now}
			out.Items = append(out.Items, LiveIdea{Suggestion: s, Priced: priced})
		}
		return nil
	})
	if err != nil {
		return LiveIdeas{}, err
	}
	sorted := strategy.SortByOdds(suggestionsOf(out.Items), strategy.ByTheoretical)
	byID := make(map[uuid.UUID]LiveIdea, len(out.Items))
	for _, i := range out.Items {
		byID[i.ID] = i
	}
	out.Items = out.Items[:0]
	for _, s := range sorted[:min(len(sorted), MaxLiveIdeas)] {
		out.Items = append(out.Items, byID[s.ID])
	}
	return out, nil
}

func suggestionsOf(items []LiveIdea) []strategy.Suggestion {
	out := make([]strategy.Suggestion, len(items))
	for i, item := range items {
		out[i] = item.Suggestion
	}
	return out
}
