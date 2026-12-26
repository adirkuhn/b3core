package strategy_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

func itmCall(ticker string, expiry time.Time, strike, close float64) market.OptionQuote {
	return market.OptionQuote{Ticker: ticker, Expiry: expiry, Kind: pricing.Call, Strike: strike, Close: close, Trades: 10, Volume: 1e5}
}

func TestEveryCallInTheMoneyIsARateTrade(t *testing.T) {
	day := calendar.Date(2026, 12, 23)
	jan, feb := calendar.Date(2027, 1, 15), calendar.Date(2027, 2, 19)
	options := []market.OptionQuote{
		itmCall("PETRA370", jan, 29.44, 12.31), // the trade of the page: pay 28.73, receive 29.44
		itmCall("PETRA380", jan, 38, 3.1),      // pays 37.94 for 38: 0.16%, below the CDI but listed
		itmCall("PETRA390", jan, 39, 2),        // pays less than its intrinsic value: a loss, left out
		itmCall("PETRA420", jan, 42, 0.5),      // out of the money, left out
		itmCall("PETRB360", feb, 36, 6),
		{Ticker: "PETRM300", Expiry: jan, Kind: pricing.Put, Strike: 30, Close: 0.1},
		itmCall("PETRA350", day, 35, 6.04), // expires today
	}
	got := strategy.RateTrades(41.04, day, options, 0.15, strategy.Fees{})
	if len(got) != 3 {
		t.Fatalf("candidates = %+v", got)
	}
	byTicker := map[string]strategy.RateCandidate{}
	for _, c := range got {
		byTicker[c.Option.Ticker] = c
	}
	page := byTicker["PETRA370"]
	if math.Abs(page.Cost-28.73) > 1e-9 || math.Abs(page.Profit-0.71) > 1e-9 || math.Abs(page.Returns.Max-0.71/28.73) > 1e-9 ||
		math.Abs(page.Extrinsic-0.71) > 1e-9 || math.Abs(page.Protection-(41.04-28.73)/41.04) > 1e-9 {
		t.Errorf("the trade of the page = %+v", page)
	}
	if page.Sessions != calendar.SessionsBetween(day, jan) || page.Returns.PerYear == nil {
		t.Errorf("sessions %d, per year %v", page.Sessions, page.Returns.PerYear)
	}
	low := byTicker["PETRA380"]
	if math.Abs(low.Returns.Max-0.06/37.94) > 1e-9 || !low.BelowCDI {
		t.Errorf("a low yield = %+v", low)
	}
	if page.BelowCDI {
		t.Error("2.5% in 16 sessions is not below the CDI")
	}
	if _, ok := byTicker["PETRB360"]; !ok {
		t.Error("a later expiry is left out")
	}
}
