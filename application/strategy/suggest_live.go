package strategy

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	appmarket "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// MaxLiveIdeas is the most ideas a live preview returns.
const MaxLiveIdeas = 50

const (
	// ReuseLiveIdeas is how long the ideas built answer a new call, priced
	// again, instead of running the engine.
	ReuseLiveIdeas = 30 * time.Second
	// KeepLiveIdeas is how long the ideas built may be priced again.
	KeepLiveIdeas = realtime.KeepIdeas
)

// LiveKeeper keeps the last ideas built for a user and share, in memory.
type LiveKeeper interface {
	Keep(user uuid.UUID, ticker string, ideas LiveIdeas, at time.Time)
	Kept(user uuid.UUID, ticker string) (LiveIdeas, time.Time, bool)
}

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
	// built are the legs as the engine priced them, which a new book prices
	// again.
	built strategy.Position
}

// LiveIdeas are the ideas of a share at the last price of Profit.
type LiveIdeas struct {
	Spot     float64
	QuotedAt time.Time
	Date     time.Time
	Items    []LiveIdea
	// analysis is the reading of the last session, which a new price of the
	// day reads again.
	analysis appmarket.Analysis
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
	keeper      LiveKeeper
}

// NewSuggestLive wires the use case. Ratings and keeper may be nil: without
// a keeper nothing is kept to price again.
func NewSuggestLive(transactor application.Transactor, analyser Analyser, market MarketData, suggestions strategy.Suggestions,
	settings RuleSource, clock application.Clock, ratings Ratings, live LiveQuotes, keeper LiveKeeper) *SuggestLive {
	return &SuggestLive{transactor, analyser, market, suggestions, settings, clock, ratings, live, keeper}
}

// book reads the fresh quotes of a share and its options, by ticker, and the
// share's own.
func (uc *SuggestLive) book(ctx context.Context, user identity.Identity, ticker string, now time.Time) (map[string]realtime.Quote, realtime.Quote, error) {
	sent, err := uc.live.Underlying(ctx, user, ticker)
	if err != nil {
		return nil, realtime.Quote{}, err
	}
	quotes := make(map[string]realtime.Quote, len(sent))
	for _, q := range sent {
		quotes[q.Ticker] = q
	}
	share, ok := quotes[ticker]
	if !ok || share.Last == nil || !share.Fresh(now) {
		return nil, realtime.Quote{}, realtime.ErrNoLiveQuote
	}
	return quotes, share, nil
}

// Priced returns the ideas last built for the user and share, at most
// KeepLiveIdeas ago, their legs priced again at the book of Profit now and
// the spot and the outlook at its last price. The probabilities stay those of
// when they were built. It returns realtime.ErrNoLiveIdeas when none are kept and
// realtime.ErrNoLiveQuote when the share has no fresh quote.
func (uc *SuggestLive) Priced(ctx context.Context, user identity.Identity, ticker string) (LiveIdeas, error) {
	now := uc.clock.Now()
	if uc.keeper == nil {
		return LiveIdeas{}, realtime.ErrNoLiveIdeas
	}
	kept, at, ok := uc.keeper.Kept(user.UserID, ticker)
	if !ok || now.Sub(at) > KeepLiveIdeas {
		return LiveIdeas{}, realtime.ErrNoLiveIdeas
	}
	quotes, share, err := uc.book(ctx, user, ticker, now)
	if err != nil {
		return LiveIdeas{}, err
	}
	return reprice(kept, quotes, share, now), nil
}

func reprice(kept LiveIdeas, quotes map[string]realtime.Quote, share realtime.Quote, now time.Time) LiveIdeas {
	out := LiveIdeas{Spot: *share.Last, QuotedAt: share.QuotedAt, Date: kept.Date, Items: make([]LiveIdea, len(kept.Items)),
		analysis: kept.analysis}
	for i, idea := range kept.Items {
		legs, priced := realtime.Reprice(idea.built, quotes, out.Spot, now)
		idea.Idea.Legs, idea.Priced = legs, priced
		idea.Outlook = outlookOf(kept.analysis, idea.Idea, out.Spot)
		out.Items[i] = idea
	}
	return out
}

// Execute returns realtime.ErrNoLiveQuote when Profit sent no fresh last
// price of the share. The probabilities are those of the mids; the legs, the
// cost and the payoff are at the book of Profit. Ideas built less than
// ReuseLiveIdeas ago answer again, priced at the book of now.
func (uc *SuggestLive) Execute(ctx context.Context, user identity.Identity, ticker string) (LiveIdeas, error) {
	now := uc.clock.Now()
	quotes, share, err := uc.book(ctx, user, ticker, now)
	if err != nil {
		return LiveIdeas{}, err
	}
	if uc.keeper != nil {
		if kept, at, ok := uc.keeper.Kept(user.UserID, ticker); ok && now.Sub(at) < ReuseLiveIdeas {
			return reprice(kept, quotes, share, now), nil
		}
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
	out := LiveIdeas{Spot: spot, QuotedAt: share.QuotedAt, Date: analysis.Date, analysis: analysis}
	atSpot := analysis
	atSpot.Close = spot
	err = uc.transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		ideas, _, err := considerOn(ctx, uc.market, atSpot, rules, quality, func(options []market.OptionQuote, selic float64) []market.OptionQuote {
			return realtime.LiveOptions(options, quotes, spot, selic, now)
		})
		if err != nil {
			return err
		}
		for _, idea := range ideas {
			built := append(strategy.Position{}, idea.Legs...)
			legs, priced := realtime.Reprice(idea.Legs, quotes, spot, now)
			idea.Legs = legs
			key := keyOf(analysis, idea.Structure)
			histories, err := uc.suggestions.Histories(ctx, user.UserID, key)
			if err != nil {
				return err
			}
			// The ID only sorts the preview; it is never stored or shown.
			s := strategy.Suggestion{ID: uuid.New(), UserID: user.UserID, Key: key, Date: analysis.Date, Idea: idea,
				History: strategy.ChooseHistory(histories), Outlook: outlookOf(analysis, idea, spot), Status: strategy.Open, CreatedAt: now}
			out.Items = append(out.Items, LiveIdea{Suggestion: s, Priced: priced, built: built})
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
	if uc.keeper != nil {
		uc.keeper.Keep(user.UserID, ticker, out, now)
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
