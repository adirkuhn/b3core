// Package httpapi serves the HTTP API described in api/openapi.yaml.
package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appalerts "github.com/adirkuhn/b3core/application/alerts"
	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	app "github.com/adirkuhn/b3core/application/identity"
	appjobs "github.com/adirkuhn/b3core/application/jobs"
	appjournal "github.com/adirkuhn/b3core/application/journal"
	appmarket "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/application/observability"
	appportfolio "github.com/adirkuhn/b3core/application/portfolio"
	apprealtime "github.com/adirkuhn/b3core/application/realtime"
	"github.com/adirkuhn/b3core/application/settings"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	appwatch "github.com/adirkuhn/b3core/application/watch"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/portfolio"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/swing"
	"github.com/adirkuhn/b3core/domain/tenancy"
	"github.com/adirkuhn/b3core/domain/watch"
)

// Pinger checks that a dependency answers. *sql.DB implements it.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// Use cases that the routes need.
type (
	// LogIn starts a session.
	LogIn interface {
		Execute(ctx context.Context, input app.LogInInput) (app.LogInOutput, error)
	}
	// LogOut ends a session.
	LogOut interface {
		Execute(ctx context.Context, input app.LogOutInput) error
	}
	// Authenticate finds the user of a session token.
	Authenticate interface {
		Execute(ctx context.Context, token string) (identity.Identity, error)
	}
	// Google sends the browser to Google and checks what it brings back.
	Google interface {
		AuthURL(ctx context.Context, state, nonce, verifier string) (string, error)
		Subject(ctx context.Context, code, nonce, verifier string) (string, error)
	}
	// LogInWithGoogle starts a session for a linked Google account.
	LogInWithGoogle interface {
		Execute(ctx context.Context, input app.GoogleInput) (app.LogInOutput, error)
	}
	// LinkGoogle links a Google account to the current user.
	LinkGoogle interface {
		Execute(ctx context.Context, input app.LinkGoogleInput) error
	}
	// Market reads market data.
	Market interface {
		Assets(ctx context.Context, filter market.AssetFilter) ([]market.AssetBar, error)
		Asset(ctx context.Context, ticker string) (appmarket.AssetDetail, error)
		Bars(ctx context.Context, ticker string, to time.Time, limit int, interval chart.Interval, adjusted bool) ([]market.AssetBar, error)
		Intraday(ctx context.Context, ticker string, to time.Time, sessions, minutes int) ([]market.IntradayBar, error)
		Chain(ctx context.Context, ticker string, expiry time.Time) (appmarket.Chain, error)
		Option(ctx context.Context, ticker string, expiry time.Time) (market.OptionQuote, error)
	}
	// ReadGamma reads the walls, flip and max pain of the open options.
	ReadGamma interface {
		Execute(ctx context.Context, ticker string) (appmarket.GammaReading, error)
	}
	// AnalyseAsset runs the quantitative engine.
	AnalyseAsset interface {
		Execute(ctx context.Context, ticker string, to time.Time) (appmarket.Analysis, error)
	}
	// MarketIdeas lists what the engine suggests after the latest session for every asset.
	MarketIdeas interface {
		Execute(ctx context.Context, f strategy.IdeaFilter) ([]strategy.Scenario, int, error)
	}
	// SuggestStrategies creates suggestions for a user.
	SuggestStrategies interface {
		Execute(ctx context.Context, input appstrategy.SuggestInput) ([]strategy.Suggestion, error)
	}
	// SimulateExit values a position before its expiry.
	SimulateExit interface {
		Execute(ctx context.Context, input appstrategy.SimulateExitInput) (appstrategy.ExitSimulation, error)
	}
	// EvaluateStrategy measures a strategy built by hand.
	EvaluateStrategy interface {
		Execute(ctx context.Context, input appstrategy.EvaluateInput) (appstrategy.Evaluation, error)
	}
	// FarPuts lists every put of a small delta of a share.
	FarPuts interface {
		Execute(ctx context.Context, input appstrategy.FarPutsInput) (appstrategy.FarPutList, error)
	}
	// RateTrades lists every rate trade of a share.
	RateTrades interface {
		Execute(ctx context.Context, input appstrategy.RateTradesInput) (appstrategy.RateTradeList, error)
	}
	// StrategyHistory draws the past price of a strategy built by hand.
	StrategyHistory interface {
		Execute(ctx context.Context, input appstrategy.EvaluateInput) (appstrategy.Symbol, error)
	}
	// SaveStrategy keeps a strategy built by hand as a suggestion.
	SaveStrategy interface {
		Execute(ctx context.Context, input appstrategy.SaveInput) (appstrategy.Saved, error)
	}
	// IgnoreSuggestion records that the user passes on a suggestion.
	IgnoreSuggestion interface {
		Execute(ctx context.Context, user identity.Identity, id uuid.UUID, origin events.Origin) error
	}
	// Suggestions reads the suggestions of a user.
	Suggestions interface {
		List(ctx context.Context, user identity.Identity, filter strategy.Filter) ([]strategy.Suggestion, error)
		Find(ctx context.Context, user identity.Identity, id uuid.UUID) (strategy.Suggestion, error)
	}
	// OpenTrade records an executed suggestion.
	OpenTrade interface {
		Execute(ctx context.Context, input appjournal.OpenTradeInput) (journal.Trade, error)
	}
	// CloseTrade records the end of a trade.
	CloseTrade interface {
		Execute(ctx context.Context, input appjournal.CloseTradeInput) (journal.Trade, error)
	}
	// Backtest reruns the engine on a past session.
	Backtest interface {
		Execute(ctx context.Context, input appstrategy.BacktestInput) (appstrategy.Backtested, error)
	}
	// BacktestHistory reruns the engine over the history of an asset.
	BacktestHistory interface {
		Execute(ctx context.Context, input appstrategy.HistoryInput) (appstrategy.History, error)
	}
	// PlanTrade sets the plan of an open trade.
	PlanTrade interface {
		Execute(ctx context.Context, input appjournal.PlanTradeInput) (journal.Trade, error)
	}
	// AdjustTrade corrects the entry of an open trade.
	AdjustTrade interface {
		Execute(ctx context.Context, input appjournal.AdjustTradeInput) (journal.Trade, error)
	}
	// CloseLeg records the exit of a leg.
	CloseLeg interface {
		Execute(ctx context.Context, input appjournal.CloseLegInput) (journal.Trade, error)
	}
	// ReopenLeg undoes the exit of a leg.
	ReopenLeg interface {
		Execute(ctx context.Context, input appjournal.ReopenLegInput) (journal.Trade, error)
	}
	// Trades reads the journal of a user.
	Trades interface {
		List(ctx context.Context, user identity.Identity, filter journal.Filter) ([]appjournal.Marked, error)
		Find(ctx context.Context, user identity.Identity, id uuid.UUID) (appjournal.Marked, error)
		Summary(ctx context.Context, user identity.Identity) (journal.Summary, error)
	}
	// AuthenticateKey finds the user of an API key.
	AuthenticateKey interface {
		Execute(ctx context.Context, token string) (app.Grant, error)
	}
	// RequestLimiter counts the requests of a user.
	RequestLimiter interface {
		Take(key string, limit int) (left int, reset time.Duration, ok bool)
	}
	// APIKeys manages API keys.
	APIKeys interface {
		Create(ctx context.Context, input app.CreateAPIKeyInput) (identity.APIKey, string, error)
		List(ctx context.Context, user identity.Identity, page identity.Page) ([]identity.APIKey, error)
		Revoke(ctx context.Context, user identity.Identity, id uuid.UUID, origin events.Origin) error
	}
	// Members manages the users of a tenant.
	Members interface {
		Create(ctx context.Context, input app.CreateMemberInput) (identity.User, error)
		List(ctx context.Context, user identity.Identity, page identity.Page) ([]identity.User, error)
		Remove(ctx context.Context, user identity.Identity, id uuid.UUID, origin events.Origin) error
	}
	// ChangePassword replaces the password of a user.
	ChangePassword interface {
		Execute(ctx context.Context, input app.ChangePasswordInput) error
	}
	// OpenTenant creates a tenant with its owner.
	OpenTenant interface {
		Execute(ctx context.Context, input app.OpenTenantInput) (app.SetUpOutput, error)
	}
	// Jobs shows the jobs and their runs.
	Jobs interface {
		Jobs(ctx context.Context) ([]appjobs.JobState, error)
		Runs(ctx context.Context, job jobs.Name, before uuid.NullUUID, limit int) ([]jobs.Run, error)
	}
	// RequestRun runs a job out of schedule.
	RequestRun interface {
		Execute(ctx context.Context, input appjobs.RequestRunInput) (uuid.UUID, error)
	}
	// SetUp creates the first tenant and platform admin.
	SetUp interface {
		Execute(ctx context.Context, input app.SetUpInput) (app.SetUpOutput, error)
	}
	// ListSettings shows the platform settings.
	ListSettings interface {
		Execute(ctx context.Context) ([]settings.Setting, error)
	}
	// ChangeSetting stores a platform setting.
	ChangeSetting interface {
		Execute(ctx context.Context, input settings.ChangeSettingInput) error
	}
	// ResetSetting removes a platform setting.
	ResetSetting interface {
		Execute(ctx context.Context, input settings.ResetSettingInput) error
	}
	// Strategies reads the catalog of the strategies of the engine.
	Strategies interface {
		List(ctx context.Context) ([]appstrategy.CatalogEntry, error)
		Get(ctx context.Context, s strategy.Structure) (appstrategy.CatalogEntry, error)
	}
	// ConfigureStrategy turns a strategy on or off and tunes it.
	ConfigureStrategy interface {
		Execute(ctx context.Context, input appstrategy.ConfigureStrategyInput) (appstrategy.CatalogEntry, error)
	}
	// ResetStrategy brings a strategy back to its defaults.
	ResetStrategy interface {
		Execute(ctx context.Context, input appstrategy.ResetStrategyInput) error
	}
	// CreateCustomStrategy builds a strategy from leg templates.
	CreateCustomStrategy interface {
		Execute(ctx context.Context, input appstrategy.CustomStrategyInput) (strategy.CustomStrategy, error)
	}
	// ChangeCustomStrategy rewrites a strategy an admin built.
	ChangeCustomStrategy interface {
		Execute(ctx context.Context, key strategy.Structure, input appstrategy.CustomStrategyInput) (strategy.CustomStrategy, error)
	}
	// DeleteCustomStrategy removes a strategy an admin built.
	DeleteCustomStrategy interface {
		Execute(ctx context.Context, key strategy.Structure, origin events.Origin) error
	}
	// PreviewStrategy tries a template on an asset without saving it.
	PreviewStrategy interface {
		Execute(ctx context.Context, input appstrategy.PreviewInput) (appstrategy.Preview, error)
	}
	// Signals lists the signals of the recent scans.
	Signals interface {
		List(ctx context.Context, user identity.Identity, f chart.SignalFilter) ([]chart.ListedSignal, int, error)
	}
	// SwingIdeas lists the ideas of swing trades of the last scan.
	SwingIdeas interface {
		List(ctx context.Context, user identity.Identity, f swing.Filter) (appmarket.SwingList, error)
	}
	// AlertRules reads and changes the alert rule of a user.
	AlertRules interface {
		Get(ctx context.Context, user identity.Identity) (alerts.Rule, error)
		Save(ctx context.Context, input appalerts.SaveRuleInput) (alerts.Rule, error)
		Remove(ctx context.Context, user identity.Identity, origin events.Origin) error
	}
	// Notifications shows the notifications of a user.
	Notifications interface {
		List(ctx context.Context, user identity.Identity, limit int) (appalerts.Listed, error)
		Previews(ctx context.Context, user identity.Identity) ([]alerts.Notification, error)
		MarkRead(ctx context.Context, user identity.Identity, origin events.Origin) (int, error)
	}
	// Telegram links the Telegram chat of a user.
	Telegram interface {
		Status(ctx context.Context, user identity.Identity) (appalerts.TelegramStatus, error)
		Link(ctx context.Context, user identity.Identity, origin events.Origin) (appalerts.TelegramLink, error)
		Unlink(ctx context.Context, user identity.Identity, origin events.Origin) error
	}
	// Watchlist reads and changes the shares a user watches.
	Watchlist interface {
		List(ctx context.Context, user identity.Identity) ([]appwatch.Summary, error)
		Save(ctx context.Context, in appwatch.SaveItemInput) (watch.Item, error)
		Remove(ctx context.Context, user identity.Identity, ticker string, origin events.Origin) error
		SaveEntry(ctx context.Context, in appwatch.SaveEntryInput) (watch.Entry, error)
		RemoveEntry(ctx context.Context, user identity.Identity, ticker string, s strategy.Structure, origin events.Origin) error
	}
	// RealtimePush stores the bars that the MetaTrader 5 of a user sends.
	RealtimePush interface {
		Execute(ctx context.Context, in apprealtime.PushInput) (apprealtime.Pushed, error)
	}
	// RealtimeTickers lists the shares whose bars a MetaTrader 5 sends, and
	// the options whose quotes a Profit sends.
	RealtimeTickers interface {
		Execute(ctx context.Context, user identity.Identity, chain bool) (apprealtime.Followed, error)
	}
	// RealtimePushQuotes stores the quotes that the Profit of a user sends.
	RealtimePushQuotes interface {
		Execute(ctx context.Context, in apprealtime.PushQuotesInput) (apprealtime.PushedQuotes, error)
	}
	// RealtimeQuotes reads the quotes that a user sent.
	RealtimeQuotes interface {
		Latest(ctx context.Context, user identity.Identity, tickers []string) ([]realtime.Quote, error)
		Underlying(ctx context.Context, user identity.Identity, share string) ([]realtime.Quote, error)
		Stats(ctx context.Context, user identity.Identity, share string) (apprealtime.Stats, error)
		History(ctx context.Context, user identity.Identity, ticker string) ([]realtime.Quote, error)
	}
	// RealtimeLiveChain values an expiry of a share with the quotes of Profit.
	RealtimeLiveChain interface {
		Execute(ctx context.Context, user identity.Identity, share string, expiry *time.Time) (apprealtime.LiveChainOutput, error)
	}
	// RealtimeIdeas builds the ideas of a share at the prices of Profit.
	RealtimeIdeas interface {
		Execute(ctx context.Context, user identity.Identity, share string) (appstrategy.LiveIdeas, error)
		Priced(ctx context.Context, user identity.Identity, share string) (appstrategy.LiveIdeas, error)
	}
	// RealtimeFocus keeps the shares a user has open in the page, for the
	// collector to follow every few seconds.
	RealtimeFocus interface {
		Mark(ctx context.Context, user identity.Identity, ticker string) error
		Read(ctx context.Context, user identity.Identity) (apprealtime.Followed, error)
	}
	// RealtimeBars reads the bars of a share that a user sent.
	RealtimeBars interface {
		Execute(ctx context.Context, user identity.Identity, ticker string) ([]realtime.Bar, error)
	}
	// Screener screens shares by the statements of their companies.
	Screener interface {
		Execute(ctx context.Context, input appfundamentals.ScreenInput) (appfundamentals.Screened, error)
		Company(ctx context.Context, user identity.Identity, ticker string) (appfundamentals.Detail, error)
	}
	// Portfolio reads the consolidated portfolio of a user.
	Portfolio interface {
		Consolidated(ctx context.Context, user identity.Identity) ([]appportfolio.Holding, error)
		Imports(ctx context.Context, user identity.Identity, filter portfolio.Filter) ([]portfolio.Import, error)
		Movements(ctx context.Context, user identity.Identity, ticker string, filter portfolio.Filter) ([]portfolio.Stored, error)
	}
	// ImportPortfolio reads an export of the investor area.
	ImportPortfolio interface {
		Execute(ctx context.Context, input appportfolio.ImportInput) (appportfolio.Imported, error)
	}
	// DeletePortfolioImport removes an import with its movements.
	DeletePortfolioImport interface {
		Execute(ctx context.Context, input appportfolio.DeleteImportInput) error
	}
	// ResolveDeadLetter retries or archives a failed delivery.
	ResolveDeadLetter interface {
		Execute(ctx context.Context, input observability.DeadLetterInput) error
	}
)

// Base is what every process needs.
type Base struct {
	Database Pinger
	Log      *slog.Logger
	// TrustedProxies are the networks whose X-Forwarded-For header is believed.
	TrustedProxies []string
}

// API contains the dependencies of the public API.
type API struct {
	Base
	LogIn        LogIn
	LogOut       LogOut
	Authenticate Authenticate

	AuthenticateKey AuthenticateKey
	Limiter         RequestLimiter
	APIKeys         APIKeys
	Members         Members
	ChangePassword  ChangePassword

	Google          Google
	LogInWithGoogle LogInWithGoogle
	LinkGoogle      LinkGoogle

	Market       Market
	AnalyseAsset AnalyseAsset
	ReadGamma    ReadGamma

	SuggestStrategies SuggestStrategies
	StrategyCatalog   Strategies
	PreviewStrategy   PreviewStrategy
	MarketIdeas       MarketIdeas
	EvaluateStrategy  EvaluateStrategy
	SimulateExit      SimulateExit
	RateTrades        RateTrades
	FarPuts           FarPuts
	StrategyHistory   StrategyHistory
	SaveStrategy      SaveStrategy
	IgnoreSuggestion  IgnoreSuggestion
	Suggestions       Suggestions
	OpenTrade         OpenTrade
	CloseTrade        CloseTrade
	AdjustTrade       AdjustTrade
	PlanTrade         PlanTrade
	Backtest          Backtest
	BacktestHistory   BacktestHistory
	CloseLeg          CloseLeg
	ReopenLeg         ReopenLeg
	Trades            Trades

	Screener           Screener
	Signals            Signals
	SwingIdeas         SwingIdeas
	AlertRules         AlertRules
	Notifications      Notifications
	Telegram           Telegram
	Watchlist          Watchlist
	RealtimePush       RealtimePush
	RealtimeTickers    RealtimeTickers
	RealtimeBars       RealtimeBars
	RealtimePushQuotes RealtimePushQuotes
	RealtimeQuotes     RealtimeQuotes
	RealtimeLiveChain  RealtimeLiveChain
	RealtimeIdeas      RealtimeIdeas
	RealtimeFocus      RealtimeFocus

	Portfolio             Portfolio
	ImportPortfolio       ImportPortfolio
	DeletePortfolioImport DeletePortfolioImport
}

// Admin contains the dependencies of the admin process.
type Admin struct {
	Base
	SetUp        SetUp
	Authenticate Authenticate

	Tenants    tenancy.Queries
	OpenTenant OpenTenant

	ListSettings  ListSettings
	ChangeSetting ChangeSetting
	ResetSetting  ResetSetting

	Strategies           Strategies
	ConfigureStrategy    ConfigureStrategy
	ResetStrategy        ResetStrategy
	CreateCustomStrategy CreateCustomStrategy
	ChangeCustomStrategy ChangeCustomStrategy
	DeleteCustomStrategy DeleteCustomStrategy

	Queries           observability.Queries
	RetryDeadLetter   ResolveDeadLetter
	ArchiveDeadLetter ResolveDeadLetter

	Jobs       Jobs
	RequestRun RequestRun

	// Consumers names the consumers of each event type.
	Consumers map[string][]string
}

// NewAPIRouter returns the routes of the public API.
func NewAPIRouter(d API) (*gin.Engine, error) {
	router, err := newRouter(d.Base)
	if err != nil {
		return nil, err
	}
	v1 := router.Group("/api/v1")
	v1.POST("/session", d.logIn)
	v1.GET("/google/start", d.startGoogle)
	v1.GET("/google/callback", d.finishGoogle)

	// These routes manage access, so an API key does not reach them.
	account := v1.Group("", d.requireSession(d.Authenticate), d.limitSession)
	account.GET("/session", getSession)
	account.DELETE("/session", d.logOut)
	account.PUT("/password", d.changePassword)
	account.GET("/api-keys", d.listAPIKeys)
	account.POST("/api-keys", d.createAPIKey)
	account.DELETE("/api-keys/:id", d.revokeAPIKey)
	account.GET("/users", d.listUsers)
	account.POST("/users", d.createMember)
	account.DELETE("/users/:id", d.removeMember)
	// A preview runs the engine for a platform admin, never for an API key.
	account.POST("/strategies/preview", requireMarketData, requirePlatformAdmin, d.previewCustomStrategy)

	private := v1.Group("", d.requireUser)
	prices := private.Group("", requireMarketData)
	prices.GET("/assets", d.listAssets)
	prices.GET("/assets/:ticker", d.getAsset)
	prices.GET("/assets/:ticker/bars", d.listBars)
	prices.GET("/assets/:ticker/analysis", d.analyseAsset)
	prices.GET("/assets/:ticker/options", d.getOptionChain)
	prices.GET("/assets/:ticker/gamma", d.readGamma)
	prices.GET("/options/:ticker", d.getOption)
	prices.POST("/assets/:ticker/suggestions", d.suggestStrategies)
	prices.POST("/assets/:ticker/strategies/evaluate", d.evaluateStrategy)
	prices.POST("/strategies/simulate", d.simulateExit)
	prices.POST("/assets/:ticker/strategies/history", d.strategyHistory)
	prices.GET("/assets/:ticker/backtest", d.backtest)
	prices.GET("/assets/:ticker/rate-trades", d.listRateTrades)
	prices.GET("/assets/:ticker/far-puts", d.listFarPuts)
	prices.GET("/assets/:ticker/backtest/history", d.backtestHistory)
	prices.GET("/assets/:ticker/fundamentals", d.getFundamentals)
	prices.GET("/screener", d.screenShares)
	prices.GET("/signals", d.listSignals)
	prices.GET("/swing-ideas", d.listSwingIdeas)
	prices.POST("/assets/:ticker/strategies", d.saveStrategy)
	prices.GET("/suggestions", d.listSuggestions)
	prices.GET("/ideas", d.listMarketIdeas)
	private.GET("/strategies/custom", d.listCustomStrategyNames)
	prices.GET("/suggestions/:id", d.getSuggestion)
	private.POST("/suggestions/:id/ignore", d.ignoreSuggestion)
	private.POST("/suggestions/:id/trade", d.openTrade)
	private.GET("/trades", d.listTrades)
	private.GET("/trades/summary", d.summariseTrades)
	private.GET("/trades/:id", d.getTrade)
	private.POST("/trades/:id/close", d.closeTrade)
	private.PUT("/trades/:id", d.adjustTrade)
	private.PUT("/trades/:id/plan", d.planTrade)
	private.POST("/trades/:id/legs/:position/exit", d.closeLeg)
	private.DELETE("/trades/:id/legs/:position/exit", d.reopenLeg)
	private.GET("/portfolio", d.getPortfolio)
	private.GET("/portfolio/imports", d.listPortfolioImports)
	private.POST("/portfolio/imports", d.importPortfolioFile)
	private.DELETE("/portfolio/imports/:id", d.deletePortfolioImport)
	private.GET("/portfolio/:ticker/movements", d.listPortfolioMovements)
	private.GET("/calendar/:date", getCalendarDay)
	private.GET("/watchlist", d.listWatchlist)
	private.GET("/realtime/tickers", d.listRealtimeTickers)
	private.POST("/realtime/bars", d.pushRealtimeBars)
	private.POST("/realtime/quotes", d.pushRealtimeQuotes)
	private.GET("/realtime/quotes", d.listRealtimeQuotes)
	private.GET("/realtime/quotes/:ticker", d.getRealtimeQuoteHistory)
	private.GET("/realtime/chain/:ticker", d.getRealtimeLiveChain)
	private.POST("/realtime/suggestions/:ticker", d.suggestRealtimeIdeas)
	private.GET("/realtime/ideas/:ticker", d.priceRealtimeIdeas)
	private.GET("/realtime/focus", d.readRealtimeFocus)
	private.PUT("/realtime/focus/:ticker", d.markRealtimeFocus)
	private.GET("/realtime/stats/:ticker", d.getRealtimeStats)
	private.GET("/realtime/signals", d.listRealtimeSignals)
	private.GET("/realtime/:ticker", d.getRealtimeBars)
	private.PUT("/watchlist/:ticker", d.saveWatchItem)
	private.DELETE("/watchlist/:ticker", d.removeWatchItem)
	private.PUT("/watchlist/:ticker/entries/:structure", d.saveWatchEntry)
	private.DELETE("/watchlist/:ticker/entries/:structure", d.removeWatchEntry)
	private.GET("/alerts/rules", d.getAlertRule)
	private.PUT("/alerts/rules", d.saveAlertRule)
	private.DELETE("/alerts/rules", d.removeAlertRule)
	private.GET("/notifications", d.listNotifications)
	private.POST("/notifications/read", d.readNotifications)
	private.GET("/notifications/telegram", d.getTelegram)
	account.POST("/notifications/telegram/link", d.linkTelegram)
	account.DELETE("/notifications/telegram", d.unlinkTelegram)
	return router, nil
}

// NewAdminRouter returns the routes of the admin process.
func NewAdminRouter(d Admin) (*gin.Engine, error) {
	router, err := newRouter(d.Base)
	if err != nil {
		return nil, err
	}
	router.POST("/api/v1/setup", d.setUp)

	admin := router.Group("/api/v1/admin", d.requireSession(d.Authenticate), requirePlatformAdmin)
	admin.GET("/tenants", d.listTenants)
	admin.POST("/tenants", d.createTenant)
	admin.GET("/settings", d.listSettings)
	admin.PUT("/settings/:key", d.changeSetting)
	admin.DELETE("/settings/:key", d.resetSetting)
	admin.GET("/strategies", d.listStrategies)
	admin.POST("/strategies", d.createCustomStrategy)
	admin.GET("/strategies/:strategy", d.getStrategy)
	admin.PUT("/strategies/:strategy", d.changeCustomStrategy)
	admin.DELETE("/strategies/:strategy", d.deleteCustomStrategy)
	admin.PUT("/strategies/:strategy/config", d.configureStrategy)
	admin.DELETE("/strategies/:strategy/config", d.resetStrategy)
	admin.GET("/jobs", d.listJobs)
	admin.GET("/jobs/:job/runs", d.listJobRuns)
	admin.POST("/jobs/:job/runs", d.requestJobRun)
	admin.GET("/event-types", d.listEventTypes)
	admin.GET("/events", d.listEvents)
	admin.GET("/events/:id", d.getEvent)
	admin.GET("/outbox", d.getOutbox)
	admin.GET("/dead-letters", d.listDeadLetters)
	admin.POST("/dead-letters/:id/retry", d.resolveDeadLetter(d.RetryDeadLetter))
	admin.POST("/dead-letters/:id/archive", d.resolveDeadLetter(d.ArchiveDeadLetter))
	return router, nil
}

func newRouter(d Base) (*gin.Engine, error) {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	if err := router.SetTrustedProxies(d.TrustedProxies); err != nil {
		return nil, fmt.Errorf("trusted proxies: %w", err)
	}
	router.HandleMethodNotAllowed = true
	router.Use(identify, secureHeaders, logRequests(d.Log), recoverPanics(d.Log), refuseOtherOrigins())
	router.NoRoute(func(c *gin.Context) { abort(c, http.StatusNotFound, "NOT_FOUND") })
	router.NoMethod(func(c *gin.Context) { abort(c, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED") })

	router.GET("/healthz", getLiveness)
	router.GET("/readyz", getReadiness(d.Database, d.Log))
	return router, nil
}
