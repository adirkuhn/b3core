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

	"github.com/adirkuhn/b3core/application/alerts"
	"github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/application/journal"
	"github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/application/portfolio"
	"github.com/adirkuhn/b3core/application/realtime"
	"github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/application/watch"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/infrastructure/clock"
	"github.com/adirkuhn/b3core/infrastructure/crypto"
	"github.com/adirkuhn/b3core/infrastructure/google"
	httpapi "github.com/adirkuhn/b3core/infrastructure/http"
	"github.com/adirkuhn/b3core/infrastructure/investor"
	"github.com/adirkuhn/b3core/infrastructure/memory"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/ratelimit"
	"github.com/adirkuhn/b3core/internal/config"
	"github.com/adirkuhn/b3core/internal/eventrecord"
)

const (
	simultaneousHashes = 4
	// liveIdeasKept bounds the ideas built at the prices of Profit that the
	// API keeps to price again: one for each user and share open.
	liveIdeasKept = 1000
)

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
	env, err := config.Require("DB_DSN", "MASTER_KEY")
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
	pool, err := db.DB()
	if err != nil {
		return err
	}
	var (
		transactor   = postgres.NewTransactor(db)
		directory    = postgres.NewDirectory(db)
		sessions     = postgres.SessionRepository{}
		recorder     = eventrecord.Recorder{}
		hasher       = crypto.NewPasswordHasher(simultaneousHashes)
		limiter      = ratelimit.NewLogins(time.Now)
		now          = clock.System{}
		values       = postgres.NewSettingsRepository(box)
		liveIdeas    = memory.NewLiveIdeas(liveIdeasKept)
		realtimeDeps = realtime.Deps{Transactor: transactor, Bars: postgres.RealtimeRepository{}, Watchlist: postgres.WatchRepository{},
			Alerts: postgres.AlertRepository{}, Daily: postgres.MarketRepository{}, Settings: values, Recorder: recorder, Clock: now,
			Sink: postgres.RealtimeQuoteRepository{}, Quotes: postgres.RealtimeQuoteRepository{}, Trades: postgres.TradeRepository{},
			Ideas: postgres.ScenarioRepository{}, Chains: postgres.MarketRepository{}, Listed: postgres.MarketRepository{}, Rates: postgres.MarketRepository{}, Focus: postgres.RealtimeFocusRepository{},
			LiveLegs: liveIdeas}
	)
	currentSettings := func(ctx context.Context) (current map[string]string, err error) {
		err = transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
			current, err = values.All(ctx)
			return err
		})
		return current, err
	}
	analyse := market.NewAnalyseAsset(transactor, postgres.MarketRepository{}, values)
	rules := strategy.RuleSource{Settings: values, Strategies: postgres.StrategyConfigRepository{}, Customs: postgres.CustomStrategyRepository{}}
	screener := fundamentals.NewScreen(transactor, postgres.TimedFundamentals{Reader: postgres.FundamentalsRepository{Log: log}, Log: log}, values)
	// The first screen should not pay for reading the whole market.
	go func() {
		started := time.Now()
		if err := screener.Warm(ctx); err != nil {
			log.Warn("screener not warmed", "error", err)
			return
		}
		log.Info("screener warmed", "took", time.Since(started).String())
	}()
	trades := journal.Store{Transactor: transactor, Suggestions: postgres.SuggestionRepository{}, Trades: postgres.TradeRepository{},
		Recorder: recorder, Clock: now}
	folio := portfolio.Deps{Transactor: transactor, Store: postgres.PortfolioRepository{}, Recorder: recorder, Clock: now}
	// The API only reads and links: the worker sends the messages.
	alertDeps := alerts.Deps{Transactor: transactor, Repository: postgres.AlertRepository{}, Chats: postgres.AlertRepository{},
		Settings: values, Recorder: recorder, Clock: now}
	router, err := httpapi.NewAPIRouter(httpapi.API{
		Base:         httpapi.Base{Database: pool, Log: log, TrustedProxies: proxies},
		LogIn:        identity.NewLogIn(directory, hasher, limiter, transactor, sessions, recorder, now),
		LogOut:       identity.NewLogOut(transactor, sessions, recorder, now),
		Authenticate: identity.NewAuthenticate(directory, transactor, sessions, now),

		AuthenticateKey: identity.NewAuthenticateKey(directory, transactor, postgres.APIKeyRepository{}, values, now),
		Limiter:         ratelimit.NewRequests(time.Now),
		APIKeys:         identity.NewAPIKeys(transactor, postgres.APIKeyRepository{}, recorder, now),
		Members:         identity.NewMembers(transactor, postgres.MemberRepository{}, hasher, recorder, now),
		ChangePassword:  identity.NewChangePassword(directory, hasher, limiter, transactor, postgres.MemberRepository{}, recorder, now),

		Google:          google.New(google.Issuer, currentSettings),
		LogInWithGoogle: identity.NewLogInWithGoogle(directory, transactor, sessions, recorder, now),
		LinkGoogle:      identity.NewLinkGoogle(transactor, postgres.UserRepository{}, recorder, now),

		Market:       market.NewBrowse(transactor, postgres.MarketRepository{}),
		AnalyseAsset: analyse,
		ReadGamma:    market.NewReadGamma(transactor, postgres.MarketRepository{}, postgres.MarketRepository{}),

		MarketIdeas:       strategy.NewBrowseIdeas(transactor, postgres.ScenarioRepository{}),
		StrategyCatalog:   strategy.NewListStrategies(transactor, postgres.StrategyConfigRepository{}, postgres.CustomStrategyRepository{}),
		PreviewStrategy:   strategy.NewPreviewCustomStrategy(transactor, analyse, postgres.MarketRepository{}, rules, now, screener),
		SuggestStrategies: strategy.NewSuggest(transactor, analyse, postgres.MarketRepository{}, postgres.SuggestionRepository{}, rules, recorder, now, screener),
		SimulateExit:      strategy.NewSimulateExit(transactor, postgres.MarketRepository{}, rules),
		EvaluateStrategy:  strategy.NewEvaluate(transactor, analyse, postgres.MarketRepository{}, rules, now),
		RateTrades:        strategy.NewRateTrades(transactor, analyse, postgres.MarketRepository{}, rules, now),
		FarPuts:           strategy.NewFarPuts(transactor, analyse, postgres.MarketRepository{}, rules, now),
		StrategyHistory:   strategy.NewSymbolHistory(transactor, analyse, postgres.MarketRepository{}, now),
		Backtest:          strategy.NewBacktest(transactor, analyse, postgres.MarketRepository{}, rules, now, screener),
		BacktestHistory:   strategy.NewBacktestHistory(transactor, analyse, postgres.MarketRepository{}, rules, now, screener),
		SaveStrategy:      strategy.NewSave(transactor, analyse, postgres.MarketRepository{}, postgres.SuggestionRepository{}, rules, recorder, now),
		IgnoreSuggestion:  strategy.NewIgnore(transactor, postgres.SuggestionRepository{}, recorder, now),
		Suggestions:       strategy.NewBrowse(transactor, postgres.SuggestionRepository{}),
		OpenTrade:         journal.NewOpenTrade(trades),
		CloseTrade:        journal.NewCloseTrade(trades),
		AdjustTrade:       journal.NewAdjustTrade(trades),
		PlanTrade:         journal.NewPlanTrade(trades, postgres.MarketRepository{}),
		CloseLeg:          journal.NewCloseLeg(trades),
		ReopenLeg:         journal.NewReopenLeg(trades),
		Trades:            journal.NewBrowse(transactor, postgres.TradeRepository{}, postgres.MarketRepository{}),

		Screener: screener,

		Signals:       market.NewBrowseSignals(transactor, postgres.SignalRepository{}, values, postgres.WatchRepository{}, now),
		SwingIdeas:    market.NewBrowseSwing(transactor, postgres.SwingRepository{}, values, postgres.WatchRepository{}),
		AlertRules:    alerts.NewRules(alertDeps),
		Notifications: alerts.NewInbox(alertDeps),
		Telegram:      alerts.NewTelegram(alertDeps),
		Watchlist: watch.NewWatchlist(watch.Deps{Transactor: transactor, Items: postgres.WatchRepository{},
			Notifications: postgres.AlertRepository{}, Bars: postgres.MarketRepository{}, Signals: postgres.SignalRepository{},
			Ideas: postgres.ScenarioRepository{}, Recorder: recorder, Clock: now}),
		RealtimePush:       realtime.NewPush(realtimeDeps),
		RealtimeTickers:    realtime.NewFollow(realtimeDeps),
		RealtimePushQuotes: realtime.NewPushQuotes(realtimeDeps),
		RealtimeQuotes:     realtime.NewReadQuotes(realtimeDeps),
		RealtimeLiveChain:  realtime.NewLiveChain(realtimeDeps),
		RealtimeIdeas: strategy.NewSuggestLive(transactor, analyse, postgres.MarketRepository{}, postgres.SuggestionRepository{}, rules, now,
			screener, realtime.NewReadQuotes(realtimeDeps), liveIdeas),
		RealtimeFocus: realtime.NewFocus(realtimeDeps),
		RealtimeBars:  realtime.NewBrowse(realtimeDeps),

		Portfolio:             portfolio.NewBrowse(transactor, postgres.PortfolioRepository{}, postgres.MarketRepository{}),
		ImportPortfolio:       portfolio.NewImportFile(folio, investor.Reader{}),
		DeletePortfolioImport: portfolio.NewDeleteImport(folio),
	})
	if err != nil {
		return err
	}
	return httpapi.Serve(ctx, addr, router, log)
}
