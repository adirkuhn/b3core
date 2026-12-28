// Command worker handles events from NATS JetStream and records the ones that
// cannot be delivered.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	appalerts "github.com/adirkuhn/b3core/application/alerts"
	appjournal "github.com/adirkuhn/b3core/application/journal"
	appwatch "github.com/adirkuhn/b3core/application/watch"
	domainsettings "github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/infrastructure/clock"
	"github.com/adirkuhn/b3core/infrastructure/consumers"
	"github.com/adirkuhn/b3core/infrastructure/crypto"
	"github.com/adirkuhn/b3core/infrastructure/messaging"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/telegram"
	"github.com/adirkuhn/b3core/internal/config"
	"github.com/adirkuhn/b3core/internal/eventrecord"
)

const publishTimeout = 5 * time.Second

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	env, err := config.Require("DB_DSN", "NATS_URL", "MASTER_KEY")
	if err != nil {
		return err
	}
	box, err := crypto.NewSecretBox(env["MASTER_KEY"])
	if err != nil {
		return err
	}
	db, err := postgres.Open(env["DB_DSN"])
	if err != nil {
		return err
	}
	conn, err := messaging.Connect(env["NATS_URL"], "worker")
	if err != nil {
		return fmt.Errorf("connect to NATS: %w", err)
	}
	defer conn.Close()
	js, err := jetstream.New(conn)
	if err != nil {
		return err
	}
	if err := messaging.EnsureStreams(ctx, js); err != nil {
		return fmt.Errorf("prepare streams: %w", err)
	}

	transactor := postgres.NewTransactor(db)
	runner := consumers.NewRunner(js, transactor, consumers.DefaultPolicy, log)
	settings := postgres.NewSettingsRepository(box)
	bot := telegram.NewClient(telegram.Host, botToken(transactor, settings))
	deps := appalerts.Deps{Transactor: transactor, Repository: postgres.AlertRepository{}, Chats: postgres.AlertRepository{},
		Messenger: bot, Settings: settings, Recorder: eventrecord.Recorder{}, Clock: clock.System{}}
	handlers := consumers.Handlers(consumers.Deps{Reader: postgres.EventStore{}, Publisher: messaging.NewPublisher(js, publishTimeout),
		Notifier: appalerts.NewNotify(deps), Deliverer: appalerts.NewDeliver(deps), Checker: appwatch.NewCheck(watchDeps(transactor)),
		Journal: appjournal.NewCheck(journalDeps(transactor, settings)), Quotes: appwatch.NewCheckQuotes(watchDeps(transactor)),
		Live: appwatch.NewCheckLive(watchDeps(transactor))})

	var running sync.WaitGroup
	for _, handler := range handlers {
		running.Go(func() { runner.Run(ctx, handler) })
	}
	running.Go(func() { consumers.NewDeadLetterRecorder(js, transactor, log).Run(ctx) })
	running.Go(func() { telegram.NewPoller(bot, appalerts.NewLinkChat(deps), log).Run(ctx) })
	log.Info("worker started", "handlers", len(handlers))
	running.Wait()
	return nil
}

// watchDeps wires the watchlists to the database.
func watchDeps(transactor *postgres.Transactor) appwatch.Deps {
	return appwatch.Deps{Transactor: transactor, Items: postgres.WatchRepository{}, Notifications: postgres.AlertRepository{},
		Bars: postgres.MarketRepository{}, Signals: postgres.SignalRepository{}, Ideas: postgres.ScenarioRepository{}, Quotes: postgres.MarketRepository{},
		Live: postgres.RealtimeQuoteRepository{}, Recorder: eventrecord.Recorder{}, Clock: clock.System{}}
}

// journalDeps wires the check of the journal to the database.
func journalDeps(transactor *postgres.Transactor, settings postgres.SettingsRepository) appjournal.CheckDeps {
	market := postgres.MarketRepository{}
	return appjournal.CheckDeps{Transactor: transactor, Trades: postgres.TradeRepository{}, Notifications: postgres.AlertRepository{},
		Bars: market, Marks: market, Rates: market, Settings: settings, Recorder: eventrecord.Recorder{}, Clock: clock.System{}}
}

// botToken reads the token of the bot from the settings of the system tenant.
func botToken(transactor *postgres.Transactor, settings postgres.SettingsRepository) telegram.TokenSource {
	return func(ctx context.Context) (string, error) {
		var token string
		err := transactor.WithTenant(ctx, domainsettings.SystemTenant, func(ctx context.Context) error {
			values, err := settings.All(ctx)
			token, _ = domainsettings.Values(values).Telegram()
			return err
		})
		return token, err
	}
}
