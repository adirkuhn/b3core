package strategy

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// RateSort orders the rate trades.
type RateSort string

// The orders of the rate trades, each from the best.
const (
	ByPerYear    RateSort = "per_year"
	ByReturn     RateSort = "return"
	ByProtection RateSort = "protection"
	ByLiquidity  RateSort = "liquidity"
	ByExpiry     RateSort = "expiry"
)

// RateTradesInput filters the rate trades of a share.
type RateTradesInput struct {
	User   identity.Identity
	Ticker string
	Sort   RateSort
	Expiry *time.Time
	// MinReturn is the least return to the expiry, as a share of the capital.
	MinReturn *float64
}

// RateTradeList is every rate trade of a share at its last session.
type RateTradeList struct {
	Ticker     string
	Date       time.Time
	Spot       float64
	Selic      float64
	Candidates []strategy.RateCandidate
}

// RateTrades lists the rate trades of a share. It saves nothing.
type RateTrades struct {
	transactor application.Transactor
	analyser   Analyser
	market     MarketData
	settings   settings.Repository
	clock      application.Clock
}

// NewRateTrades wires the use case.
func NewRateTrades(transactor application.Transactor, analyser Analyser, market MarketData, settings settings.Repository,
	clock application.Clock) *RateTrades {
	return &RateTrades{transactor, analyser, market, settings, clock}
}

// Execute refuses prices of a session long gone with market.ErrOutdatedPrices.
func (uc *RateTrades) Execute(ctx context.Context, in RateTradesInput) (RateTradeList, error) {
	analysis, err := uc.analyser.Execute(ctx, in.Ticker, calendar.Today(uc.clock.Now()))
	if err != nil {
		return RateTradeList{}, err
	}
	if analysis.Outdated {
		return RateTradeList{}, market.ErrOutdatedPrices
	}
	var options []market.OptionQuote
	var rate market.Rate
	err = uc.transactor.WithTenant(ctx, in.User.TenantID, func(ctx context.Context) (err error) {
		if options, err = uc.market.OptionsOn(ctx, analysis.Ticker, analysis.Date); err != nil {
			return fmt.Errorf("rate trades: options: %w", err)
		}
		if rate, err = uc.market.RateOn(ctx, analysis.Date); err != nil {
			return fmt.Errorf("rate trades: rate: %w", err)
		}
		return nil
	})
	if err != nil {
		return RateTradeList{}, err
	}
	rules, err := rulesOf(ctx, uc.transactor, uc.settings)
	if err != nil {
		return RateTradeList{}, fmt.Errorf("rate trades: settings: %w", err)
	}
	out := RateTradeList{Ticker: analysis.Ticker, Date: analysis.Date, Spot: analysis.Close, Selic: rate.Selic}
	for _, c := range strategy.RateTrades(analysis.Close, analysis.Date, options, rate.Selic, rules.Fees) {
		if in.Expiry != nil && !c.Option.Expiry.Equal(*in.Expiry) || in.MinReturn != nil && c.Returns.Max < *in.MinReturn {
			continue
		}
		out.Candidates = append(out.Candidates, c)
	}
	slices.SortFunc(out.Candidates, func(a, b strategy.RateCandidate) int {
		return cmp.Or(compareRate(in.Sort, a, b), cmp.Compare(a.Option.Ticker, b.Option.Ticker))
	})
	return out, nil
}

func compareRate(s RateSort, a, b strategy.RateCandidate) int {
	switch s {
	case ByReturn:
		return cmp.Compare(b.Returns.Max, a.Returns.Max)
	case ByProtection:
		return cmp.Compare(b.Protection, a.Protection)
	case ByLiquidity:
		return cmp.Compare(b.Option.Volume, a.Option.Volume)
	case ByExpiry:
		return cmp.Or(a.Option.Expiry.Compare(b.Option.Expiry), cmp.Compare(a.Option.Strike, b.Option.Strike))
	default:
		return cmp.Compare(perYear(b), perYear(a))
	}
}

// perYear puts a yield too big to be a number first.
func perYear(c strategy.RateCandidate) float64 {
	if c.Returns.PerYear == nil {
		return 1e18
	}
	return *c.Returns.PerYear
}
