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
	QuotesTickers  = "jobs.delayed_quotes_tickers"
	HistoryYears   = "market.history_years"
	OptionYears    = "market.option_history_years"

	DebitMinSessions = "strategy.debit_min_sessions"
	MaxDebitShare    = "strategy.max_debit_share"
	RateMinYield     = "strategy.rate_min_yield"
)

// Definition declares a setting. All values are text.
type Definition struct {
	Key         string
	Description string
	// Secret values are stored encrypted and never shown again.
	Secret bool
	// Default applies while the setting has no value. It may be empty.
	Default string
	valid   func(value string) bool
}

var definitions = []Definition{
	{Key: APIMarketData, Description: "Whether API keys can read prices: on or off", Default: "on",
		valid: func(v string) bool { return v == "on" || v == "off" }},
	{Key: APIRequestsPerMinute, Description: "Requests per minute that a user can send with API keys", Default: "120",
		valid: isWhole(1, 6000)},
	{Key: PublicURL, Description: "HTTPS origin under which browsers reach the platform", valid: isOrigin},
	{Key: Overbought, Description: "RSI above which an asset counts as overbought", Default: "70", valid: isNumber(50, 100)},
	{Key: Oversold, Description: "RSI below which an asset counts as oversold", Default: "30", valid: isNumber(0, 50)},
	{Key: TrendADX, Description: "Lowest ADX of a trend", Default: "25", valid: isNumber(0, 100)},
	{Key: GoogleClientID, Description: "OAuth client ID for the Google login", valid: isText},
	{Key: GoogleClientSecret, Description: "OAuth client secret for the Google login", Secret: true, valid: isText},
	{Key: PricesTime, Description: "Time of the daily price import, in São Paulo", Default: "21:00", valid: isTime},
	{Key: QuotesInterval, Description: "Minutes between updates of delayed quotes, or 0 to turn them off", Default: "0",
		valid: func(v string) bool { return v == "0" || isWhole(5, 120)(v) }},
	{Key: QuotesTickers, Description: "Assets with delayed quotes, separated by commas, at most 50", valid: isTickers},
	{Key: RatesTime, Description: "Time of the daily rate import, in São Paulo", Default: "09:30", valid: isTime},
	{Key: HistoryYears, Description: "Years of history to keep complete, at most back to 1998: each session, missing sessions are imported after the daily ones", Default: "2",
		valid: isWhole(0, jobs.MaxHistoryYears)},
	{Key: OptionYears, Description: "Years of history that keep option prices and the option files of B3; older sessions keep equities, funds and indices only", Default: "2",
		valid: isWhole(0, jobs.MaxHistoryYears)},
	{Key: DebitMinSessions, Description: "Fewest sessions from a suggested debit spread to its expiry", Default: "30",
		valid: isWhole(10, 60)},
	{Key: MaxDebitShare, Description: "Most a suggested debit spread may cost, as a share of the distance between its strikes: 0.25 leaves 3 to gain for 1 to lose", Default: "0.25",
		valid: isNumber(0.1, 0.5)},
	{Key: RateMinYield, Description: "Least a suggested rate trade must earn to the expiry, as a share of the capital: 0.02 is 2%", Default: "0.02",
		valid: isNumber(0.005, 0.1)},
}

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

func isText(value string) bool {
	return value != "" && len(value) <= 2000 && utf8.ValidString(value) && strings.TrimSpace(value) == value &&
		!strings.ContainsFunc(value, unicode.IsControl)
}

func isNumber(low, high float64) func(string) bool {
	return func(value string) bool {
		n, err := strconv.ParseFloat(value, 64)
		return err == nil && n >= low && n <= high
	}
}

func isWhole(low, high int) func(string) bool {
	return func(value string) bool {
		n, err := strconv.Atoi(value)
		return err == nil && n >= low && n <= high
	}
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
