package consumers

import (
	"context"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

const reconnectDelay = 5 * time.Second

type processFunc func(ctx context.Context, msg jetstream.Msg, meta *jetstream.MsgMetadata)

// consume passes messages to process, one at a time, until the context ends. A
// message in progress is finished first. Problems with the server are logged
// and retried.
func consume(ctx context.Context, js jetstream.JetStream, log *slog.Logger, stream string, config jetstream.ConsumerConfig, process processFunc) {
	log = log.With("consumer", config.Durable)
	for {
		err := consumeUntilError(ctx, js, stream, config, process)
		if ctx.Err() != nil {
			return
		}
		log.ErrorContext(ctx, "consumer interrupted", "error", err, "retry_in", reconnectDelay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(reconnectDelay):
		}
	}
}

func consumeUntilError(ctx context.Context, js jetstream.JetStream, stream string, config jetstream.ConsumerConfig, process processFunc) error {
	consumer, err := js.CreateOrUpdateConsumer(ctx, stream, config)
	if err != nil {
		return err
	}
	// Fetching ahead would start the acknowledgement timer of waiting messages.
	messages, err := consumer.Messages(jetstream.PullMaxMessages(1))
	if err != nil {
		return err
	}
	defer messages.Stop()
	defer context.AfterFunc(ctx, messages.Stop)()
	for {
		msg, err := messages.Next()
		if err != nil {
			return err
		}
		meta, err := msg.Metadata()
		if err != nil {
			return err
		}
		process(context.WithoutCancel(ctx), msg, meta)
	}
}

// settle reports the outcome to the server. If that fails, the server delivers
// the message again, which is safe.
func settle(ctx context.Context, log *slog.Logger, report func() error) {
	if err := report(); err != nil {
		log.WarnContext(ctx, "could not settle message", "error", err)
	}
}
