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
	"github.com/adirkuhn/b3core/domain/swing"
)

// SwingMarket provides what the scan of the swing trades reads.
type SwingMarket interface {
	SignalMarket
	// Traded returns every share, fund and receipt with prices of the session.
	Traded(ctx context.Context, date time.Time) ([]string, error)
}

// ScanSwing makes the ideas of swing trades after a session, with how often
// plans like them worked in the liquid stocks.
type ScanSwing struct {
	transactor application.Transactor
	market     SwingMarket
	readings   swing.Readings
	settings   settings.Repository
	recorder   events.Recorder
	clock      application.Clock
}

// NewScanSwing wires the use case.
func NewScanSwing(transactor application.Transactor, market SwingMarket, readings swing.Readings, settings settings.Repository,
	recorder events.Recorder, clock application.Clock) *ScanSwing {
	return &ScanSwing{transactor, market, readings, settings, recorder, clock}
}

// Execute reads every share that traded in the session and replaces the ideas
// of the session before. It returns the number of ideas.
func (uc *ScanSwing) Execute(ctx context.Context, input ImportInput) (int, error) {
	var traded, liquid []string
	var thresholds chart.Thresholds
	err := uc.inSystem(ctx, func(ctx context.Context) error {
		all, err := uc.settings.All(ctx)
		if err != nil {
			return err
		}
		values := settings.Values(all)
		thresholds = values.Thresholds()
		_, _, sessions := values.Screen()
		if liquid, err = uc.market.Liquid(ctx, input.Date, sessions, values.SignalsMinLiquidity()); err != nil {
			return fmt.Errorf("read liquid shares: %w", err)
		}
		if traded, err = uc.market.Traded(ctx, input.Date); err != nil {
			return fmt.Errorf("read traded shares: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if len(liquid) == 0 {
		return 0, fmt.Errorf("%w: no liquid share traded on %s", market.ErrNotPublished, input.Date.Format(time.DateOnly))
	}
	counted := map[string]bool{}
	for _, ticker := range liquid {
		counted[ticker] = true
	}
	// The reading takes a while, so it holds no transaction.
	drafts, record := make([]swing.Draft, len(traded)), swing.Record{}
	for i, ticker := range traded {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if drafts[i], err = uc.draft(ctx, ticker, input.Date, thresholds); err != nil {
			return 0, err
		}
		if counted[ticker] {
			record.Add(drafts[i].Record)
		}
	}
	readings, ideas := make([]swing.Reading, len(traded)), 0
	for i, d := range drafts {
		readings[i] = d.Reading(record)
		readings[i].Ticker = traded[i]
		ideas += len(readings[i].Ideas)
	}
	return uc.save(ctx, input, readings, ideas, record.Cases())
}

func (uc *ScanSwing) draft(ctx context.Context, ticker string, date time.Time, t chart.Thresholds) (swing.Draft, error) {
	var bars []market.AssetBar
	err := uc.inSystem(ctx, func(ctx context.Context) (err error) {
		bars, err = uc.market.Bars(ctx, ticker, date, swing.Bars)
		return err
	})
	if err != nil {
		return swing.Draft{}, fmt.Errorf("read bars of %s: %w", ticker, err)
	}
	return swing.Read(adjusted(bars), t).Draft(), nil
}

func (uc *ScanSwing) save(ctx context.Context, input ImportInput, readings []swing.Reading, ideas, cases int) (int, error) {
	stored := 0
	err := uc.inSystem(ctx, func(ctx context.Context) error {
		replaced, err := uc.readings.Replace(ctx, input.Date, readings)
		if err != nil || !replaced {
			return err
		}
		stored = ideas
		event, err := events.NewSwingScanned(settings.SystemTenant, events.SwingScannedPayload{
			Session: input.Date.Format(time.DateOnly), Shares: len(readings), Ideas: ideas, Cases: cases}, input.Origin, uc.clock.Now())
		if err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
	return stored, err
}

func (uc *ScanSwing) inSystem(ctx context.Context, fn func(context.Context) error) error {
	return uc.transactor.WithTenant(ctx, settings.SystemTenant, fn)
}
