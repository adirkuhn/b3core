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

	"github.com/adirkuhn/b3core/infrastructure/consumers"
	"github.com/adirkuhn/b3core/infrastructure/messaging"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/internal/config"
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
	env, err := config.Require("DB_DSN", "NATS_URL")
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
	handlers := []consumers.Handler{
		consumers.NewDeadLetterRetrier(postgres.EventStore{}, messaging.NewPublisher(js, publishTimeout)),
	}

	var running sync.WaitGroup
	for _, handler := range handlers {
		running.Go(func() { runner.Run(ctx, handler) })
	}
	running.Go(func() { consumers.NewDeadLetterRecorder(js, transactor, log).Run(ctx) })
	log.Info("worker started", "handlers", len(handlers))
	running.Wait()
	return nil
}
