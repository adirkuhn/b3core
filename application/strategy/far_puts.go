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

// The deltas of a far put, as the user asked: a small chance of exercise.
const (
	farLeastDelta = 0.03
	farMostDelta  = 0.12
)

// FarSort orders the far puts.
type FarSort string

// The orders of the far puts, each from the best.
const (
	FarByChance    FarSort = "chance"
	FarByPerYear   FarSort = "per_year"
	FarByReturn    FarSort = "return"
	FarByDistance  FarSort = "distance"
	FarByLiquidity FarSort = "liquidity"
	FarByExpiry    FarSort = "expiry"
)

// FarPutsInput filters the far puts of a share.
type FarPutsInput struct {
	User   identity.Identity
	Ticker string
	Sort   FarSort
	Expiry *time.Time
	// MinReturn is the least return to the expiry, as a share of the capital.
	MinReturn *float64
}

// FarPutList is every far put of a share at its last session.
type FarPutList struct {
	Ticker     string
	Date       time.Time
	Spot       float64
	Selic      float64
	Candidates []strategy.FarPut
}

// FarPuts lists the puts of a small delta of a share. It saves nothing.
type FarPuts struct {
	transactor application.Transactor
	analyser   Analyser
	market     MarketData
	settings   settings.Repository
	clock      application.Clock
}

// NewFarPuts wires the use case.
func NewFarPuts(transactor application.Transactor, analyser Analyser, market MarketData, settings settings.Repository,
	clock application.Clock) *FarPuts {
	return &FarPuts{transactor, analyser, market, settings, clock}
}

// Execute refuses prices of a session long gone with market.ErrOutdatedPrices.
func (uc *FarPuts) Execute(ctx context.Context, in FarPutsInput) (FarPutList, error) {
	analysis, err := uc.analyser.Execute(ctx, in.Ticker, calendar.Today(uc.clock.Now()))
	if err != nil {
		return FarPutList{}, err
	}
	if analysis.Outdated {
		return FarPutList{}, market.ErrOutdatedPrices
	}
	var options []market.OptionQuote
	var rate market.Rate
	err = uc.transactor.WithTenant(ctx, in.User.TenantID, func(ctx context.Context) (err error) {
		if options, err = uc.market.OptionsOn(ctx, analysis.Ticker, analysis.Date); err != nil {
			return fmt.Errorf("far puts: options: %w", err)
		}
		if rate, err = uc.market.RateOn(ctx, analysis.Date); err != nil {
			return fmt.Errorf("far puts: rate: %w", err)
		}
		return nil
	})
	if err != nil {
		return FarPutList{}, err
	}
	rules, err := rulesOf(ctx, uc.transactor, uc.settings)
	if err != nil {
		return FarPutList{}, fmt.Errorf("far puts: settings: %w", err)
	}
	out := FarPutList{Ticker: analysis.Ticker, Date: analysis.Date, Spot: analysis.Close, Selic: rate.Selic}
	for _, c := range strategy.FarPuts(analysis.Close, analysis.Date, options, rate.Selic, farLeastDelta, farMostDelta, rules.Fees) {
		if in.Expiry != nil && !c.Option.Expiry.Equal(*in.Expiry) || in.MinReturn != nil && c.Returns.Max < *in.MinReturn {
			continue
		}
		out.Candidates = append(out.Candidates, c)
	}
	slices.SortFunc(out.Candidates, func(a, b strategy.FarPut) int {
		return cmp.Or(compareFar(in.Sort, a, b), cmp.Compare(a.Option.Ticker, b.Option.Ticker))
	})
	return out, nil
}

func compareFar(s FarSort, a, b strategy.FarPut) int {
	switch s {
	case FarByPerYear:
		return cmp.Compare(farPerYear(b), farPerYear(a))
	case FarByReturn:
		return cmp.Compare(b.Returns.Max, a.Returns.Max)
	case FarByDistance:
		return cmp.Compare(b.Distance, a.Distance)
	case FarByLiquidity:
		return cmp.Compare(b.Option.Volume, a.Option.Volume)
	case FarByExpiry:
		return cmp.Or(a.Option.Expiry.Compare(b.Option.Expiry), cmp.Compare(b.Option.Strike, a.Option.Strike))
	default:
		return cmp.Compare(a.Exercise, b.Exercise)
	}
}

// farPerYear puts a yield too big to be a number first.
func farPerYear(c strategy.FarPut) float64 {
	if c.Returns.PerYear == nil {
		return 1e18
	}
	return *c.Returns.PerYear
}
