// Package settings declares what a platform admin can configure at runtime.
package settings

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/urn"
)

// SystemTenant owns the settings and all events that belong to no customer.
var SystemTenant = uuid.MustParse("00000000-0000-0000-0000-000000000001")

var (
	// ErrUnknownKey means that no such setting is declared.
	ErrUnknownKey = errors.New("settings: unknown key")
	// ErrInvalidValue means that the value does not fit the setting.
	ErrInvalidValue = errors.New("settings: invalid value")
)

// The declared keys.
const (
	APIMarketData        = "api.market_data"
	APIRequestsPerMinute = "api.requests_per_minute"

	PublicURL          = "app.public_url"
	GoogleClientID     = "google.client_id"
	GoogleClientSecret = "google.client_secret"

	TrendADX   = "chart.trend_adx"
	Oversold   = "chart.rsi_oversold"
	Overbought = "chart.rsi_overbought"

	RatesTime      = "jobs.rates_time"
	PricesTime     = "jobs.daily_prices_time"
	QuotesInterval = "jobs.delayed_quotes_minutes"
	// RealtimeRetention is how many days the bars of MetaTrader 5 and the
	// quotes of Profit stay.
	RealtimeRetention = "realtime.retention_days"
	QuotesTickers     = "jobs.delayed_quotes_tickers"
	HistoryYears      = "market.history_years"
	OptionYears       = "market.option_history_years"

	DebitMinSessions  = "strategy.debit_min_sessions"
	MaxDebitShare     = "strategy.max_debit_share"
	MarginShock       = "strategy.margin_shock"
	RollExtrinsic     = "strategy.roll_extrinsic"
	RollReduction     = "strategy.roll_reduction"
	MeshStep          = "strategy.mesh_step"
	RateMinYield      = "strategy.rate_min_yield"
	CheapIVRank       = "strategy.cheap_iv_rank"
	CheapIVPercentile = "strategy.cheap_iv_percentile"
	RichIVRank        = "strategy.rich_iv_rank"
	RichIVPercentile  = "strategy.rich_iv_percentile"
	ShortPremium      = "strategy.short_premium"
	OptionFee         = "strategy.fee_option"
	StockFee          = "strategy.fee_stock"
	BoxFee            = "strategy.fee_box"

	ScreenMinLiquidity     = "screener.min_liquidity"
	ScreenSessions         = "screener.liquidity_sessions"
	ScreenMinDividendYield = "screener.min_dividend_yield"
	ScreenMinPE            = "screener.min_price_earnings"
	ScreenMaxPE            = "screener.max_price_earnings"
	ScreenMinROE           = "screener.min_return_on_equity"
	ScreenMinNetMargin     = "screener.min_net_margin"
	ScreenMaxNetDebt       = "screener.max_net_debt_to_ebitda"

	SignalsMinLiquidity = "signals.min_liquidity"
	SignalsTopShares    = "signals.top_shares"
	TelegramBotToken    = "telegram.bot_token"
	TelegramBotUsername = "telegram.bot_username"
)

// Group gathers the settings that change one part of the platform.
type Group string

// The groups, in the order the admin screen shows them.
const (
	GroupHistory  Group = "history"
	GroupSchedule Group = "schedule"
	GroupQuotes   Group = "quotes"
	GroupChart    Group = "chart"
	GroupStrategy Group = "strategy"
	GroupScreener Group = "screener"
	GroupAlerts   Group = "alerts"
	GroupAPI      Group = "api"
	GroupSite     Group = "site"
)

// Groups returns the groups in their order.
func Groups() []Group {
	return []Group{GroupHistory, GroupSchedule, GroupQuotes, GroupChart, GroupStrategy, GroupScreener, GroupAlerts, GroupAPI, GroupSite}
}

// Kind tells what a value is, which decides how it is checked and entered.
type Kind string

// The kinds.
const (
	KindText    Kind = "text"
	KindSecret  Kind = "secret"
	KindWhole   Kind = "whole"
	KindNumber  Kind = "number"
	KindShare   Kind = "share" // a fraction such as 0.25 for 25%
	KindTime    Kind = "time"  // HH:MM in São Paulo
	KindSwitch  Kind = "switch"
	KindTickers Kind = "tickers"
	KindOrigin  Kind = "origin"
)

// Definition declares a setting. All values are text.
type Definition struct {
	Key         string
	Description string
	Group       Group
	Kind        Kind
	// Min and Max bound the numeric kinds, both included.
	Min *float64
	Max *float64
	// ZeroTurnsOff allows 0 below Min, to turn something off.
	ZeroTurnsOff bool
	// Secret values are stored encrypted and never shown again.
	Secret bool
	// Default applies while the setting has no value. It may be empty.
	Default string
}

func bounds(low, high float64) (*float64, *float64) { return &low, &high }

var definitions = func() []Definition {
	d := []Definition{
		{Key: APIMarketData, Group: GroupAPI, Kind: KindSwitch, Description: "Whether API keys can read prices: on or off", Default: "on"},
		{Key: APIRequestsPerMinute, Group: GroupAPI, Kind: KindWhole, Description: "Requests per minute that a user can send with API keys", Default: "120"},
		{Key: PublicURL, Group: GroupSite, Kind: KindOrigin, Description: "HTTPS origin under which browsers reach the platform"},
		{Key: Overbought, Group: GroupChart, Kind: KindNumber, Description: "RSI above which an asset counts as overbought", Default: "70"},
		{Key: Oversold, Group: GroupChart, Kind: KindNumber, Description: "RSI below which an asset counts as oversold", Default: "30"},
		{Key: TrendADX, Group: GroupChart, Kind: KindNumber, Description: "Lowest ADX of a trend", Default: "25"},
		{Key: GoogleClientID, Group: GroupSite, Kind: KindText, Description: "OAuth client ID for the Google login"},
		{Key: GoogleClientSecret, Group: GroupSite, Kind: KindSecret, Secret: true, Description: "OAuth client secret for the Google login"},
		{Key: PricesTime, Group: GroupSchedule, Kind: KindTime, Description: "Time of the daily price import, in São Paulo", Default: "21:00"},
		{Key: QuotesInterval, Group: GroupQuotes, Kind: KindWhole, ZeroTurnsOff: true, Description: "Minutes between updates of delayed quotes, or 0 to turn them off", Default: "0"},
		{Key: QuotesTickers, Group: GroupQuotes, Kind: KindTickers, Description: "Assets with delayed quotes, separated by commas, at most 50"},
		{Key: RatesTime, Group: GroupSchedule, Kind: KindTime, Description: "Time of the daily rate import, in São Paulo", Default: "09:30"},
		{Key: HistoryYears, Group: GroupHistory, Kind: KindWhole, Description: "Years of history to keep complete, at most back to 1998: each session, missing sessions are imported after the daily ones", Default: "2"},
		{Key: OptionYears, Group: GroupHistory, Kind: KindWhole, Description: "Years of history that keep option prices and the option files of B3; older sessions keep equities, funds and indices only", Default: "2"},
		{Key: RealtimeRetention, Group: GroupQuotes, Kind: KindWhole, Description: "Days that the 5-minute bars of MetaTrader 5 and the quotes of each minute of Profit that each user sends are kept", Default: "30"},
		{Key: ScreenSessions, Group: GroupScreener, Kind: KindWhole, Description: "Sessions over which the traded value is averaged", Default: "21"},
		{Key: ScreenMaxNetDebt, Group: GroupScreener, Kind: KindNumber, Description: "Net debt to EBITDA below which a share passes; net cash always passes", Default: "3"},
		{Key: ScreenMaxPE, Group: GroupScreener, Kind: KindNumber, Description: "Highest price to earnings that passes", Default: "15"},
		{Key: ScreenMinDividendYield, Group: GroupScreener, Kind: KindShare, Description: "Dividend yield above which a share passes: 0.06 is 6%", Default: "0.06"},
		{Key: ScreenMinLiquidity, Group: GroupScreener, Kind: KindNumber, Description: "Least average traded value per session, in reais, for a share to be screened", Default: "2500000"},
		{Key: ScreenMinNetMargin, Group: GroupScreener, Kind: KindShare, Description: "Least net margin that passes: 0.1 is 10%", Default: "0.1"},
		{Key: ScreenMinPE, Group: GroupScreener, Kind: KindNumber, Description: "Lowest price to earnings that passes", Default: "3"},
		{Key: ScreenMinROE, Group: GroupScreener, Kind: KindShare, Description: "Least return on equity that passes: 0.12 is 12%", Default: "0.12"},
		{Key: SignalsMinLiquidity, Group: GroupAlerts, Kind: KindNumber, Description: "Least average traded value per session, in reais, for a share to be scanned for signals after each session", Default: "2500000"},
		{Key: SignalsTopShares, Group: GroupAlerts, Kind: KindWhole, Description: "How many of the most traded shares the Sinais page lists, besides those each user watches", Default: "50"},
		{Key: CheapIVPercentile, Group: GroupStrategy, Kind: KindShare, Description: "IV Percentile below which options count as cheap, if the IV Rank agrees", Default: "0.3"},
		{Key: CheapIVRank, Group: GroupStrategy, Kind: KindShare, Description: "IV Rank below which options count as cheap, if the IV Percentile agrees, and are suggested to buy", Default: "0.25"},
		{Key: DebitMinSessions, Group: GroupStrategy, Kind: KindWhole, Description: "Fewest sessions from a suggested debit spread to its expiry", Default: "30"},
		{Key: BoxFee, Group: GroupStrategy, Kind: KindShare, Description: "Fees of B3 for an individual on the premiums of a box of four legs, instead of those of options; its exercise at the expiry is free: 0.00039 is 0.039%", Default: "0.00039"},
		{Key: OptionFee, Group: GroupStrategy, Kind: KindShare, Description: "Fees of B3 for an individual on the premium of each option traded, that the returns of an idea are net of: 0.00134 is 0.134%", Default: "0.00134"},
		{Key: StockFee, Group: GroupStrategy, Kind: KindShare, Description: "Fees of B3 for an individual on the value of shares traded, and on the strike of an option exercised: 0.0003 is 0.03%", Default: "0.0003"},
		{Key: MarginShock, Group: GroupStrategy, Kind: KindShare, Description: "Move of the price, down or up, that the margin estimate of an idea stands: 0.15 is 15%. An estimate, not the margin of B3", Default: "0.15"},
		{Key: MaxDebitShare, Group: GroupStrategy, Kind: KindShare, Description: "Most a suggested debit spread may cost, as a share of the distance between its strikes: 0.25 leaves 3 to gain for 1 to lose", Default: "0.25"},
		{Key: MeshStep, Group: GroupStrategy, Kind: KindShare, Description: "Rise of the price past the last lot of a mesh of fences that calls for the next lot: 0.03 is 3%", Default: "0.03"},
		{Key: RateMinYield, Group: GroupStrategy, Kind: KindShare, Description: "Least a suggested rate trade must earn to the expiry, as a share of the capital: 0.02 is 2%", Default: "0.02"},
		{Key: RichIVPercentile, Group: GroupStrategy, Kind: KindShare, Description: "IV Percentile from which options count as rich, if the IV Rank agrees", Default: "0.5"},
		{Key: RichIVRank, Group: GroupStrategy, Kind: KindShare, Description: "IV Rank from which options count as rich, if the IV Percentile agrees, and are suggested to sell", Default: "0.5"},
		{Key: RollExtrinsic, Group: GroupStrategy, Kind: KindNumber, Description: "Least time value, in reais, besides a month of the Selic on the strike, of the series an option sold in the money rolls to", Default: "0.30"},
		{Key: RollReduction, Group: GroupStrategy, Kind: KindShare, Description: "Share of the options sold left behind at a roll: 0.1 rolls 90 of 100", Default: "0.1"},
		{Key: ShortPremium, Group: GroupStrategy, Kind: KindSwitch, Description: "Whether the engine sells puts on good companies and protected calls on weak ones, 45 days away: on or off", Default: "off"},
		{Key: TelegramBotToken, Group: GroupAlerts, Kind: KindSecret, Secret: true, Description: "Token of the Telegram bot that sends the alerts, from BotFather"},
		{Key: TelegramBotUsername, Group: GroupAlerts, Kind: KindText, Description: "Username of the Telegram bot, without the @, for the link that connects a chat"},
	}
	limits := map[string][2]float64{
		APIRequestsPerMinute: {1, 6000}, Overbought: {50, 100}, Oversold: {0, 50}, TrendADX: {0, 100},
		QuotesInterval: {5, 120}, RealtimeRetention: {1, 90}, HistoryYears: {0, jobs.MaxHistoryYears}, OptionYears: {0, jobs.MaxHistoryYears},
		DebitMinSessions: {10, 60}, MaxDebitShare: {0.1, 0.5}, MarginShock: {0.05, 0.5},
		MeshStep: {0.01, 0.2}, RollExtrinsic: {0, 5}, RollReduction: {0, 0.5}, RateMinYield: {0.005, 0.1},
		OptionFee: {0, 0.01}, StockFee: {0, 0.01}, BoxFee: {0, 0.01},
		// Cheap stays below rich, so that no reading is both.
		CheapIVRank: {0.05, 0.5}, CheapIVPercentile: {0.05, 0.5}, RichIVRank: {0.5, 0.95}, RichIVPercentile: {0.5, 0.95},
		ScreenMinLiquidity: {0, 1e10}, SignalsMinLiquidity: {0, 1e10}, SignalsTopShares: {10, 300}, ScreenSessions: {5, 252}, ScreenMinDividendYield: {0, 0.5}, ScreenMinPE: {0, 100},
		ScreenMaxPE: {1, 200}, ScreenMinROE: {0, 1}, ScreenMinNetMargin: {0, 1}, ScreenMaxNetDebt: {0, 20},
	}
	for i := range d {
		if l, ok := limits[d[i].Key]; ok {
			d[i].Min, d[i].Max = bounds(l[0], l[1])
		}
	}
	return d
}()

// Definitions returns all settings, ordered by key.
func Definitions() []Definition {
	return append([]Definition(nil), definitions...)
}

// Find returns the definition of a key or ErrUnknownKey.
func Find(key string) (Definition, error) {
	for _, d := range definitions {
		if d.Key == key {
			return d, nil
		}
	}
	return Definition{}, ErrUnknownKey
}

// URI returns the canonical URI of the setting.
func (d Definition) URI() string { return urn.Prefix + "setting:" + d.Key }

// Validate returns ErrInvalidValue when the setting cannot have this value.
func (d Definition) Validate(value string) error {
	if !d.valid(value) {
		return ErrInvalidValue
	}
	return nil
}

func (d Definition) valid(value string) bool {
	switch d.Kind {
	case KindText, KindSecret:
		return isText(value)
	case KindSwitch:
		return value == "on" || value == "off"
	case KindTime:
		return isTime(value)
	case KindTickers:
		return isTickers(value)
	case KindOrigin:
		return isOrigin(value)
	case KindWhole:
		n, err := strconv.Atoi(value)
		return err == nil && (d.ZeroTurnsOff && n == 0 || d.within(float64(n)))
	case KindNumber, KindShare:
		n, err := strconv.ParseFloat(value, 64)
		return err == nil && (d.ZeroTurnsOff && n == 0 || d.within(n))
	}
	return false
}

func (d Definition) within(n float64) bool {
	return d.Min != nil && d.Max != nil && n >= *d.Min && n <= *d.Max
}

func isText(value string) bool {
	return value != "" && len(value) <= 2000 && utf8.ValidString(value) && strings.TrimSpace(value) == value &&
		!strings.ContainsFunc(value, unicode.IsControl)
}

func isTime(value string) bool {
	_, err := time.Parse("15:04", value)
	return err == nil && len(value) == 5
}

var tickers = regexp.MustCompile(`^[A-Z0-9]{5,12}(,[A-Z0-9]{5,12}){0,49}$`)

func isTickers(value string) bool { return tickers.MatchString(value) }

func isOrigin(value string) bool {
	u, err := url.Parse(value)
	return err == nil && isText(value) && u.Scheme == "https" && u.Host != "" && u.User == nil && value == "https://"+u.Host
}

// Repository stores the values in the active transaction of the system tenant.
type Repository interface {
	// All returns the stored values by key.
	All(ctx context.Context) (map[string]string, error)
	Save(ctx context.Context, definition Definition, value string) error
	// Delete reports whether the setting had a value.
	Delete(ctx context.Context, key string) (bool, error)
}
