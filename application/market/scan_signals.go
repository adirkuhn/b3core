package market

import (
	"context"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// SignalMarket provides what the scan reads.
type SignalMarket interface {
	// Liquid returns the shares traded in the session whose average traded
	// value over the last sessions is at least the minimum.
	Liquid(ctx context.Context, date time.Time, sessions int, minimum float64) ([]string, error)
	Bars(ctx context.Context, ticker string, to time.Time, limit int) ([]market.AssetBar, error)
}

// Detect finds setups in a series of prices adjusted for splits.
type Detect func(bars []chart.Bar) []chart.Setup

// ScanSignals looks for setups in every liquid share after a session.
type ScanSignals struct {
	transactor application.Transactor
	market     SignalMarket
	signals    chart.Signals
	settings   settings.Repository
	recorder   events.Recorder
	clock      application.Clock
	detect     Detect
}

// NewScanSignals wires the use case.
func NewScanSignals(transactor application.Transactor, market SignalMarket, signals chart.Signals, settings settings.Repository,
	recorder events.Recorder, clock application.Clock, detect Detect) *ScanSignals {
	return &ScanSignals{transactor, market, signals, settings, recorder, clock, detect}
}

// Execute stores the setups that the session can still confirm and records
// what is new in it. It returns the number of signals it stored.
func (uc *ScanSignals) Execute(ctx context.Context, input ImportInput) (int, error) {
	var stored int
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.settings.All(ctx)
		if err != nil {
			return err
		}
		_, _, sessions := settings.Values(values).Screen()
		tickers, err := uc.market.Liquid(ctx, input.Date, sessions, settings.Values(values).SignalsMinLiquidity())
		if err != nil {
			return fmt.Errorf("read liquid shares: %w", err)
		}
		if len(tickers) == 0 {
			return fmt.Errorf("%w: no liquid share traded on %s", market.ErrNotPublished, input.Date.Format(time.DateOnly))
		}
		var found []chart.Signal
		for _, ticker := range tickers {
			bars, err := uc.market.Bars(ctx, ticker, input.Date, AnalysedBars)
			if err != nil {
				return fmt.Errorf("read bars of %s: %w", ticker, err)
			}
			if len(bars) == 0 || !bars[len(bars)-1].Date.Equal(input.Date) {
				continue
			}
			prices := make([]chart.Bar, len(bars))
			for i, b := range bars {
				prices[i] = b.Bar
			}
			prices = chart.Adjusted(prices)
			found = append(found, chart.Recent(ticker, prices, uc.detect(prices))...)
		}
		if len(found) == 0 {
			return nil
		}
		saved, err := uc.signals.Save(ctx, found)
		if err != nil {
			return err
		}
		stored = len(found)
		for _, s := range saved {
			if err := uc.tell(ctx, input, s); err != nil {
				return err
			}
		}
		return nil
	})
	return stored, err
}

func (uc *ScanSignals) tell(ctx context.Context, input ImportInput, s chart.Saved) error {
	kind, ok := s.Tells(input.Date)
	if !ok {
		return nil
	}
	payload := events.SignalPayload{Ticker: s.Ticker, Setup: string(s.Setup.Name), Direction: string(s.Setup.Direction),
		Date: s.Setup.Date.Format(time.DateOnly)}
	if s.Setup.Level != nil {
		payload.Level = *s.Setup.Level
	}
	build := events.NewSignalDetected
	if kind == chart.SignalConfirmed {
		payload.ConfirmedOn = s.Setup.ConfirmedOn.Format(time.DateOnly)
		build = events.NewSignalConfirmed
	}
	event, err := build(settings.SystemTenant, s.URI(), payload, input.Origin, uc.clock.Now())
	if err != nil {
		return err
	}
	return uc.recorder.Record(ctx, event)
}
