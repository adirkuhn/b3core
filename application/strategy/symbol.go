package strategy

import (
	"context"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// symbolSessions is how far back the price of a structure is drawn: about a
// year, more than any option lives.
const symbolSessions = 260

// SymbolData reads the past prices of an asset and of its options.
type SymbolData interface {
	OptionsOn(ctx context.Context, ticker string, date time.Time) ([]market.OptionQuote, error)
	Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error)
	OptionCloses(ctx context.Context, expiry time.Time, tickers []string, from time.Time) ([]strategy.LegClose, error)
}

// Symbol is the net price of one unit of a structure in its past sessions.
type Symbol struct {
	Ticker string
	// Units is how many units the orders hold.
	Units  int
	Legs   strategy.Position
	Points []strategy.SymbolPoint
}

// SymbolHistory draws a structure like a symbol of its own, from the
// stored prices of its legs. It saves nothing.
type SymbolHistory struct {
	transactor application.Transactor
	analyser   Analyser
	market     SymbolData
	clock      application.Clock
}

// NewSymbolHistory wires the use case.
func NewSymbolHistory(transactor application.Transactor, analyser Analyser, market SymbolData, clock application.Clock) *SymbolHistory {
	return &SymbolHistory{transactor, analyser, market, clock}
}

// Execute composes the orders at the last session and prices them back.
func (uc *SymbolHistory) Execute(ctx context.Context, input EvaluateInput) (Symbol, error) {
	// The analysis reads the market in a transaction of its own.
	analysis, err := uc.analyser.Execute(ctx, input.Ticker, calendar.Today(uc.clock.Now()))
	if err != nil {
		return Symbol{}, err
	}
	var s Symbol
	err = uc.transactor.WithTenant(ctx, input.User.TenantID, func(ctx context.Context) error {
		options, err := uc.market.OptionsOn(ctx, analysis.Ticker, analysis.Date)
		if err != nil {
			return fmt.Errorf("symbol: options: %w", err)
		}
		legs, expiry, err := strategy.Compose(analysis.Ticker, analysis.Close, options, input.Orders)
		if err != nil {
			return err
		}
		bars, err := uc.market.Bars(ctx, analysis.Ticker, analysis.Date, symbolSessions)
		if err != nil {
			return fmt.Errorf("symbol: bars: %w", err)
		}
		if len(bars) == 0 {
			return market.ErrAssetNotFound
		}
		spots := make(map[time.Time]float64, len(bars))
		for _, b := range bars {
			spots[b.Date] = b.Close
		}
		var tickers []string
		for _, l := range legs {
			if l.Instrument != strategy.Stock {
				tickers = append(tickers, l.Ticker)
			}
		}
		var closes []strategy.LegClose
		if len(tickers) > 0 {
			if closes, err = uc.market.OptionCloses(ctx, expiry, tickers, bars[0].Date); err != nil {
				return fmt.Errorf("symbol: option closes: %w", err)
			}
		}
		unit, units := strategy.PerUnit(legs)
		s = Symbol{Ticker: analysis.Ticker, Units: units, Legs: unit, Points: strategy.SymbolOf(unit, closes, spots)}
		return nil
	})
	return s, err
}
