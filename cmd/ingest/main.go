// Command ingest plans and runs the jobs that import market data.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/application/jobs"
	"github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/application/strategy"
	appwatch "github.com/adirkuhn/b3core/application/watch"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	domain "github.com/adirkuhn/b3core/domain/jobs"
	marketdata "github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/infrastructure/b3"
	"github.com/adirkuhn/b3core/infrastructure/bcb"
	"github.com/adirkuhn/b3core/infrastructure/clock"
	"github.com/adirkuhn/b3core/infrastructure/cvm"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/internal/config"
	"github.com/adirkuhn/b3core/internal/eventrecord"
)

const (
	// idle is how long to wait when nothing is due.
	idle = 15 * time.Second
	// quotePause separates two requests for delayed quotes.
	quotePause = time.Second
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("ingest stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	env, err := config.Require("DB_DSN")
	if err != nil {
		return err
	}
	db, err := postgres.Open(env["DB_DSN"])
	if err != nil {
		return err
	}
	var (
		transactor = postgres.NewTransactor(db)
		settings   = postgres.NewSettingsRepository(nil) // the role sees no secrets
		runs       = postgres.JobRepository{}
		recorder   = eventrecord.Recorder{}
		now        = clock.System{}
		store      = market.Store{Transactor: transactor, Writer: postgres.MarketRepository{}, Recorder: recorder, Clock: now}
		exchange   = b3.NewClient(b3.Public)
		rates      = market.NewImportRates(bcb.NewClient(bcb.Host), store)
	)
	plan := jobs.NewPlanRuns(transactor, settings, runs, now)
	next := jobs.NewRunNext(transactor, runs, recorder, now, map[domain.Name]jobs.Work{
		domain.Rates:         work(rates),
		domain.DailyPrices:   work(market.NewImportDailyPrices(exchange, settings, store)),
		domain.YearlyPrices:  work(market.NewImportYearlyPrices(exchange, settings, store)),
		domain.DelayedQuotes: work(market.NewUpdateQuotes(exchange, settings, store, postgres.MarketRepository{}, quotePause)),
		domain.History:       work(market.NewImportHistory(rates, runs, settings, store)),
		domain.B3Premiums:    work(market.NewImportOptionReferences(marketdata.PremiumFile, exchange, store)),
		domain.B3PriceReport: work(market.NewImportOptionReferences(marketdata.PriceReport, exchange, store)),
		domain.Intraday:      work(market.NewImportIntraday(exchange, store)),
		domain.Fundamentals: work(fundamentals.NewImport(transactor, cvm.NewClient(cvm.Host), postgres.FundamentalsRepository{},
			recorder, now)),
		domain.Signals: work(market.NewScanSignals(transactor, signalMarket{postgres.SignalRepository{}, postgres.MarketRepository{}},
			postgres.SignalRepository{}, settings, recorder, now, chart.Setups)),
		domain.SwingIdeas: work(market.NewScanSwing(transactor, swingMarket{signalMarket{postgres.SignalRepository{}, postgres.MarketRepository{}},
			postgres.SwingRepository{}}, postgres.SwingRepository{}, settings, recorder, now)),
		domain.Watch: work(appwatch.NewReady(transactor, postgres.JobRepository{}, recorder, now)),
		domain.Scenarios: work(strategy.NewUpdateScenarios(transactor, postgres.MarketRepository{}, postgres.ScenarioRepository{},
			strategy.RuleSource{Settings: settings, Strategies: postgres.StrategyConfigRepository{}, Customs: postgres.CustomStrategyRepository{}}, recorder, now, fundamentals.NewScreen(transactor, postgres.FundamentalsRepository{}, settings))),
	})
	log.Info("ingest started")
	for ctx.Err() == nil {
		if !step(ctx, plan, next, log) {
			select {
			case <-ctx.Done():
			case <-time.After(idle):
			}
		}
	}
	return nil
}

type importer interface {
	Execute(ctx context.Context, input market.ImportInput) (int, error)
}

// signalMarket joins the reads of the scan.
type signalMarket struct {
	postgres.SignalRepository
	postgres.MarketRepository
}

// swingMarket joins the reads of the scan of the swing trades.
type swingMarket struct {
	signalMarket
	swings postgres.SwingRepository
}

func (m swingMarket) Traded(ctx context.Context, date time.Time) ([]string, error) {
	return m.swings.Traded(ctx, date)
}

func work(uc importer) jobs.Work {
	return func(ctx context.Context, date time.Time, origin events.Origin) (int, error) {
		return uc.Execute(ctx, market.ImportInput{Date: date, Origin: origin})
	}
}

// step runs at most one job. It returns false when nothing was due or the
// database is not reachable.
func step(ctx context.Context, plan *jobs.PlanRuns, next *jobs.RunNext, log *slog.Logger) bool {
	if err := plan.Execute(ctx); err != nil && ctx.Err() == nil {
		log.Error("could not plan jobs", "error", err)
		return false
	}
	run, found, err := next.Execute(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("job queue does not work", "error", err)
		}
		return false
	}
	if found {
		log.Info("job ended", "run_id", run.ID, "job", run.Job, "date", run.ReferenceDate.Format(time.DateOnly),
			"status", run.Status, "attempts", run.Attempts, "records", run.Records, "error", run.Error)
	}
	return found
}
