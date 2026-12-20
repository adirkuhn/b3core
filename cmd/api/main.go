// Command api serves the public HTTP API.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/infrastructure/clock"
	"github.com/adirkuhn/b3core/infrastructure/crypto"
	httpapi "github.com/adirkuhn/b3core/infrastructure/http"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/ratelimit"
	"github.com/adirkuhn/b3core/internal/config"
	"github.com/adirkuhn/b3core/internal/eventrecord"
)

const simultaneousHashes = 4

func main() {
	addr := flag.String("addr", ":8080", "address to listen on")
	proxies := flag.String("trusted-proxies", "", "comma separated networks whose X-Forwarded-For header is believed")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *addr, config.List(*proxies), log); err != nil {
		log.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, addr string, proxies []string, log *slog.Logger) error {
	env, err := config.Require("DB_DSN")
	if err != nil {
		return err
	}
	db, err := postgres.Open(env["DB_DSN"])
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	var (
		transactor = postgres.NewTransactor(db)
		directory  = postgres.NewDirectory(db)
		sessions   = postgres.SessionRepository{}
		recorder   = eventrecord.Recorder{}
		hasher     = crypto.NewPasswordHasher(simultaneousHashes)
		limiter    = ratelimit.NewLogins(time.Now)
		now        = clock.System{}
	)
	router, err := httpapi.NewAPIRouter(httpapi.API{
		Base:         httpapi.Base{Database: pool, Log: log, TrustedProxies: proxies},
		LogIn:        identity.NewLogIn(directory, hasher, limiter, transactor, sessions, recorder, now),
		LogOut:       identity.NewLogOut(transactor, sessions, recorder, now),
		Authenticate: identity.NewAuthenticate(directory, transactor, sessions, now),
	})
	if err != nil {
		return err
	}
	return httpapi.Serve(ctx, addr, router, log)
}
