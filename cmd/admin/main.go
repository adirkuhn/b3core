// Command admin serves the setup and the admin API. It can read the operational
// data of all tenants, so it runs apart from the public API.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/application/jobs"
	"github.com/adirkuhn/b3core/application/observability"
	"github.com/adirkuhn/b3core/application/settings"
	"github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/application/tenancy"
	"github.com/adirkuhn/b3core/infrastructure/clock"
	"github.com/adirkuhn/b3core/infrastructure/consumers"
	"github.com/adirkuhn/b3core/infrastructure/crypto"
	httpapi "github.com/adirkuhn/b3core/infrastructure/http"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/internal/config"
	"github.com/adirkuhn/b3core/internal/eventrecord"
)

func main() {
	addr := flag.String("addr", ":8081", "address to listen on")
	proxies := flag.String("trusted-proxies", "", "comma separated networks whose X-Forwarded-For header is believed")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *addr, config.List(*proxies), log); err != nil {
		log.Error("admin stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, addr string, proxies []string, log *slog.Logger) error {
	env, err := config.Require("DB_DSN", "MASTER_KEY")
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
	box, err := crypto.NewSecretBox(env["MASTER_KEY"])
	if err != nil {
		return err
	}
	guard, err := setupGuard(db.WithContext(ctx), log)
	if err != nil {
		return err
	}
	var (
		hasher       = crypto.NewPasswordHasher(1)
		transactor   = postgres.NewTransactor(db)
		recorder     = eventrecord.Recorder{}
		now          = clock.System{}
		sessions     = postgres.SessionRepository{}
		deadLetters  = postgres.DeadLetterRepository{}
		values       = postgres.NewSettingsRepository(box)
		createTenant = tenancy.NewCreateTenant(transactor, postgres.TenantRepository{}, recorder, now)
	)
	router, err := httpapi.NewAdminRouter(httpapi.Admin{
		Base:                 httpapi.Base{Database: pool, Log: log, TrustedProxies: proxies},
		SetUp:                identity.NewSetUp(guard, hasher, transactor, createTenant, postgres.UserRepository{}, recorder, now),
		Tenants:              postgres.NewTenantQueries(db),
		OpenTenant:           identity.NewOpenTenant(hasher, transactor, createTenant, postgres.UserRepository{}, recorder, now),
		Authenticate:         identity.NewAuthenticate(postgres.NewDirectory(db), transactor, sessions, now),
		ListSettings:         settings.NewListSettings(transactor, values),
		ChangeSetting:        settings.NewChangeSetting(transactor, values, recorder, now),
		ResetSetting:         settings.NewResetSetting(transactor, values, recorder, now),
		Strategies:           strategy.NewListStrategies(transactor, postgres.StrategyConfigRepository{}, postgres.CustomStrategyRepository{}),
		ConfigureStrategy:    strategy.NewConfigureStrategy(transactor, postgres.StrategyConfigRepository{}, recorder, now),
		ResetStrategy:        strategy.NewResetStrategy(transactor, postgres.StrategyConfigRepository{}, recorder, now),
		CreateCustomStrategy: strategy.NewCreateCustomStrategy(transactor, postgres.CustomStrategyRepository{}, recorder, now),
		ChangeCustomStrategy: strategy.NewChangeCustomStrategy(transactor, postgres.CustomStrategyRepository{}, recorder, now),
		DeleteCustomStrategy: strategy.NewDeleteCustomStrategy(transactor, postgres.CustomStrategyRepository{}, recorder, now),
		Queries:              postgres.NewObservabilityQueries(db),
		RetryDeadLetter:      observability.NewRetryDeadLetter(transactor, deadLetters, recorder, now),
		ArchiveDeadLetter:    observability.NewArchiveDeadLetter(transactor, deadLetters, recorder, now),
		Jobs:                 jobs.NewListJobs(transactor, postgres.JobRepository{}),
		RequestRun:           jobs.NewRequestRun(transactor, postgres.JobRepository{}, recorder, now),
		Consumers:            consumers.Subscriptions(),
	})
	if err != nil {
		return err
	}
	return httpapi.Serve(ctx, addr, router, log)
}
