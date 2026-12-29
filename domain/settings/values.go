package settings

import (
	"strconv"
	"strings"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// Values are the stored settings by key.
type Values map[string]string

// Get returns the value of a declared setting, or its default.
func (v Values) Get(key string) string {
	if value, ok := v[key]; ok {
		return value
	}
	d, err := Find(key)
	if err != nil {
		return ""
	}
	return d.Default
}

// The conversions below cannot fail, because only valid values are stored.

func (v Values) number(key string) float64 {
	n, _ := strconv.ParseFloat(v.Get(key), 64)
	return n
}

func (v Values) timeOfDay(key string) time.Duration {
	t, _ := time.Parse("15:04", v.Get(key))
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute
}

// Thresholds returns the configuration of the chart analysis.
func (v Values) Thresholds() chart.Thresholds {
	return chart.Thresholds{TrendADX: v.number(TrendADX), Oversold: v.number(Oversold), Overbought: v.number(Overbought)}
}

// Rules returns the limits of the suggestions.
func (v Values) Rules() strategy.Rules {
	return strategy.Rules{MaxDebitShare: v.number(MaxDebitShare), DebitMinSessions: int(v.number(DebitMinSessions)),
		RateMinYield: v.number(RateMinYield), CheapRank: v.number(CheapIVRank), CheapPercentile: v.number(CheapIVPercentile),
		RichRank: v.number(RichIVRank), RichPercentile: v.number(RichIVPercentile), Premium: v.Get(ShortPremium) == "on",
		MarginShock: v.number(MarginShock),
		Fees:        strategy.Fees{Option: v.number(OptionFee), Stock: v.number(StockFee), Box: v.number(BoxFee)}}
}

// Checks returns the numbers of the checks of the journal.
func (v Values) Checks() journal.CheckRules {
	return journal.CheckRules{RollExtrinsic: v.number(RollExtrinsic), RollReduction: v.number(RollReduction), MeshStep: v.number(MeshStep)}
}

// RealtimeRetention returns how long the bars of MetaTrader 5 stay.
func (v Values) RealtimeRetention() time.Duration {
	return time.Duration(v.number(RealtimeRetention)) * 24 * time.Hour
}

// Schedule returns the configuration of the jobs.
func (v Values) Schedule() jobs.Schedule {
	return jobs.Schedule{RatesAt: v.timeOfDay(RatesTime), PricesAt: v.timeOfDay(PricesTime),
		QuotesEvery: time.Duration(v.number(QuotesInterval)) * time.Minute, HistoryYears: int(v.number(HistoryYears))}
}

// OptionsSince returns the first session of the history whose options are
// kept. The sessions of today always keep them.
func (v Values) OptionsSince(today time.Time) time.Time {
	return today.AddDate(-int(v.number(OptionYears)), 0, 0)
}

// QuotedTickers returns the assets with delayed quotes.
func (v Values) QuotedTickers() []string {
	if v.Get(QuotesTickers) == "" {
		return nil
	}
	return strings.Split(v.Get(QuotesTickers), ",")
}

// APIPolicy returns what API keys may do, and how often.
func (v Values) APIPolicy() (marketData bool, requestsPerMinute int) {
	return v.Get(APIMarketData) == "on", int(v.number(APIRequestsPerMinute))
}

// Screen returns the thresholds of the screener, the least traded value and
// the sessions it is averaged over.
func (v Values) Screen() (th fundamentals.Thresholds, minLiquidity float64, sessions int) {
	th = fundamentals.DefaultThresholds()
	th.MinDividendYield, th.MinPriceEarnings, th.MaxPriceEarnings = v.number(ScreenMinDividendYield), v.number(ScreenMinPE), v.number(ScreenMaxPE)
	th.MinROE, th.MinNetMargin, th.MaxNetDebt = v.number(ScreenMinROE), v.number(ScreenMinNetMargin), v.number(ScreenMaxNetDebt)
	return th, v.number(ScreenMinLiquidity), int(v.number(ScreenSessions))
}

// SignalsMinLiquidity returns the least traded value of a scanned share.
func (v Values) SignalsMinLiquidity() float64 { return v.number(SignalsMinLiquidity) }

// SignalsTopShares returns how many of the most traded shares the signals
// list.
func (v Values) SignalsTopShares() int { return int(v.number(SignalsTopShares)) }

// Telegram returns the token and the username of the bot, empty when unset.
func (v Values) Telegram() (token, username string) {
	return v.Get(TelegramBotToken), v.Get(TelegramBotUsername)
}
