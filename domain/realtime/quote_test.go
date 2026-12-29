package realtime_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/realtime"
)

func quote(ticker string, at time.Time) realtime.Quote {
	return realtime.Quote{Ticker: ticker, Last: new(7.75), Bid: new(7.66), Ask: new(7.71), QuotedAt: at}
}

func TestPushedQuotesAreChecked(t *testing.T) {
	good := []realtime.Quote{quote("PETR4", now), quote("PETRA359", now.Add(-9*time.Minute)), quote("PETRL394W5", now.Add(30*time.Second)),
		{Ticker: "BOVA11", QuotedAt: now}}
	if err := realtime.CheckQuotes(good, now); err != nil {
		t.Errorf("good quotes: %v", err)
	}
	traded := now.Add(-5 * 24 * time.Hour)
	for name, q := range map[string]realtime.Quote{
		"too old":         quote("PETR4", now.Add(-11*time.Minute)),
		"in the future":   quote("PETR4", now.Add(2*time.Minute)),
		"not a ticker":    quote("petr4", now),
		"generic ticker":  quote("BOVA", now),
		"no price":        {Ticker: "PETR4", QuotedAt: now, Last: new(0.0)},
		"negative bid":    {Ticker: "PETR4", QuotedAt: now, Bid: new(-1.0)},
		"huge":            {Ticker: "PETR4", QuotedAt: now, Ask: new(2e6)},
		"negative trades": {Ticker: "PETR4", QuotedAt: now, Trades: new(int64(-1))},
		"negative volume": {Ticker: "PETR4", QuotedAt: now, Volume: new(-1.0)},
	} {
		if err := realtime.CheckQuotes([]realtime.Quote{q}, now); !errors.Is(err, realtime.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := realtime.CheckQuotes([]realtime.Quote{{Ticker: "PETRA31", QuotedAt: now, TradedAt: &traded}}, now); err != nil {
		t.Errorf("an option that traded days ago: %v", err)
	}
	if err := realtime.CheckQuotes([]realtime.Quote{quote("PETR4", now), quote("PETR4", now)}, now); !errors.Is(err, realtime.ErrInvalid) {
		t.Errorf("twice the same ticker: %v", err)
	}
	many := make([]realtime.Quote, realtime.MaxQuotes+1)
	for i := range many {
		many[i] = quote("PETR4", now)
	}
	if err := realtime.CheckQuotes(many, now); !errors.Is(err, realtime.ErrInvalid) {
		t.Errorf("too many: %v", err)
	}
	if err := realtime.CheckQuotes(nil, now); !errors.Is(err, realtime.ErrInvalid) {
		t.Errorf("none: %v", err)
	}
}

func TestAQuoteIsFreshForFifteenMinutesOfTheSameDay(t *testing.T) {
	if !quote("PETR4", now.Add(-14*time.Minute)).Fresh(now) {
		t.Error("14 minutes old is fresh")
	}
	if quote("PETR4", now.Add(-16*time.Minute)).Fresh(now) {
		t.Error("16 minutes old is stale")
	}
	midnight := time.Date(2026, 12, 23, 3, 5, 0, 0, time.UTC) // 00:05 in São Paulo
	if quote("PETR4", midnight.Add(-10*time.Minute)).Fresh(midnight) {
		t.Error("a quote of the day before is stale")
	}
}

func TestALegBoughtPaysTheAskAndALegSoldGetsTheBid(t *testing.T) {
	q := realtime.Quote{Ticker: "PETRA359", Last: new(7.75), Bid: new(7.66), Ask: new(7.71), QuotedAt: now, TradedAt: new(now.Add(-time.Hour))}
	if p, ok := q.PriceFor(true, now); !ok || p != 7.71 {
		t.Errorf("bought: %v %v", p, ok)
	}
	if p, ok := q.PriceFor(false, now); !ok || p != 7.66 {
		t.Errorf("sold: %v %v", p, ok)
	}
	q.Ask, q.Bid = nil, nil
	if p, ok := q.PriceFor(true, now); !ok || p != 7.75 {
		t.Errorf("no offer, traded today: %v %v", p, ok)
	}
	q.TradedAt = new(now.Add(-48 * time.Hour))
	if _, ok := q.PriceFor(true, now); ok {
		t.Error("no offer and no trade today has no price")
	}
}

func TestAQuoteSpreadIsTheAskOverTheBid(t *testing.T) {
	q := quote("PETRA31", now)
	q.Bid, q.Ask = new(11.41), new(12.51)
	if s, ok := q.Spread(); !ok || s < 1.0999 || s > 1.1001 {
		t.Errorf("spread %v %v", s, ok)
	}
	q.Bid = nil
	if _, ok := q.Spread(); ok {
		t.Error("no bid, no spread")
	}
}

func TestTheChainAroundTheMoneyLeavesOutWeeklies(t *testing.T) {
	var chain []market.OptionQuote
	for strike := 30; strike <= 50; strike++ {
		for _, kind := range []pricing.Kind{pricing.Call, pricing.Put} {
			letter := "A"
			if kind == pricing.Put {
				letter = "M"
			}
			chain = append(chain, market.OptionQuote{Ticker: fmt.Sprintf("PETR%s%d", letter, strike), Kind: kind, Strike: float64(strike), Spot: 41.14})
		}
	}
	chain = append(chain, market.OptionQuote{Ticker: "PETRA41W2", Kind: pricing.Call, Strike: 41, Spot: 41.14})
	got := realtime.AroundTheMoney(chain, 2)
	want := []string{"PETRA40", "PETRA41", "PETRA42", "PETRA43", "PETRM40", "PETRM41", "PETRM42", "PETRM43"}
	if !slices.Equal(got, want) {
		t.Errorf("AroundTheMoney() = %v, want %v", got, want)
	}
	if got := realtime.AroundTheMoney(chain[len(chain)-1:], 2); len(got) != 0 {
		t.Errorf("a weekly chain = %v", got)
	}
}

func TestAQuoteSentForARoundStaysFreshForIt(t *testing.T) {
	q := quote("PETRL394W5", now.Add(-19*time.Minute))
	q.FreshFor = 20 * time.Minute
	if !q.Fresh(now) {
		t.Error("19 minutes old, fresh for 20, is fresh")
	}
	if want := q.QuotedAt.Add(20 * time.Minute); !q.FreshUntil().Equal(want) {
		t.Errorf("FreshUntil() = %v, want %v", q.FreshUntil(), want)
	}
	q.QuotedAt = now.Add(-21 * time.Minute)
	if q.Fresh(now) {
		t.Error("21 minutes old, fresh for 20, is stale")
	}
	if d := quote("PETR4", now).FreshUntil().Sub(now); d != realtime.Fresh {
		t.Errorf("a quote without FreshFor is fresh for %v", d)
	}
	for _, d := range []time.Duration{30 * time.Second, 21 * time.Minute, -time.Minute} {
		q := quote("PETR4", now)
		q.FreshFor = d
		if err := realtime.CheckQuotes([]realtime.Quote{q}, now); !errors.Is(err, realtime.ErrInvalid) {
			t.Errorf("fresh for %v: %v", d, err)
		}
	}
	for _, d := range []time.Duration{0, time.Minute, realtime.MaxFresh} {
		q := quote("PETR4", now)
		q.FreshFor = d
		if err := realtime.CheckQuotes([]realtime.Quote{q}, now); err != nil {
			t.Errorf("fresh for %v: %v", d, err)
		}
	}
}

func TestTheWeekliesAroundTheMoneyLeaveOutTheMonthlies(t *testing.T) {
	var chain []market.OptionQuote
	for strike := 38; strike <= 44; strike++ {
		chain = append(chain, market.OptionQuote{Ticker: fmt.Sprintf("PETRA%dW2", strike), Kind: pricing.Call, Strike: float64(strike), Spot: 41.14},
			market.OptionQuote{Ticker: fmt.Sprintf("PETRA%d", strike), Kind: pricing.Call, Strike: float64(strike), Spot: 41.14})
	}
	got := realtime.WeekliesAround(chain, 1)
	if want := []string{"PETRA41W2", "PETRA42W2"}; !slices.Equal(got, want) {
		t.Errorf("WeekliesAround() = %v, want %v", got, want)
	}
}

func TestAnInvalidQuoteTellsWhichAndWhy(t *testing.T) {
	quotes := []realtime.Quote{quote("PETR4", now), {Ticker: "PETRA359", QuotedAt: now, Bid: new(-1.0)}}
	err := realtime.CheckQuotes(quotes, now)
	var bad *realtime.QuoteError
	if !errors.Is(err, realtime.ErrInvalid) || !errors.As(err, &bad) || bad.Index != 1 || bad.Field != "bid" || bad.Code != "INVALID_PRICE" {
		t.Fatalf("CheckQuotes() = %v", err)
	}
	for name, tt := range map[string]struct {
		q           realtime.Quote
		field, code string
	}{
		"too old":   {quote("PETR4", now.Add(-11*time.Minute)), "quoted_at", "TOO_OLD"},
		"ahead":     {quote("PETR4", now.Add(2*time.Minute)), "quoted_at", "AHEAD_OF_TIME"},
		"ticker":    {quote("BOVA", now), "ticker", "INVALID_TICKER"},
		"volume":    {realtime.Quote{Ticker: "PETR4", QuotedAt: now, Volume: new(-1.0)}, "volume", "INVALID_VOLUME"},
		"trades":    {realtime.Quote{Ticker: "PETR4", QuotedAt: now, Trades: new(int64(-1))}, "trades", "INVALID_TRADES"},
		"fresh for": {realtime.Quote{Ticker: "PETR4", QuotedAt: now, FreshFor: time.Second}, "fresh_for", "INVALID_FRESH_FOR"},
	} {
		err := realtime.CheckQuotes([]realtime.Quote{tt.q}, now)
		if !errors.As(err, &bad) || bad.Index != 0 || bad.Field != tt.field || bad.Code != tt.code {
			t.Errorf("%s: %v", name, err)
		}
	}
	err = realtime.CheckQuotes([]realtime.Quote{quote("PETR4", now), quote("PETR4", now)}, now)
	if !errors.As(err, &bad) || bad.Index != 1 || bad.Code != "DUPLICATE_TICKER" {
		t.Errorf("twice: %v", err)
	}
}

func TestATradeTimeOutOfReachIsLeftOutNotRefused(t *testing.T) {
	// Profit tells an option that never traded with the zero date of OLE.
	never := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	quotes := []realtime.Quote{
		{Ticker: "PETRA1W1", Bid: new(0.01), QuotedAt: now, TradedAt: &never},
		{Ticker: "PETRA2W1", Bid: new(0.01), QuotedAt: now, TradedAt: new(now.Add(5 * time.Minute))},
		{Ticker: "PETRA359", Bid: new(7.66), QuotedAt: now, TradedAt: new(now.Add(-time.Hour))},
	}
	got := realtime.CleanQuotes(quotes, now)
	if got[0].TradedAt != nil || got[1].TradedAt != nil || got[2].TradedAt == nil || quotes[0].TradedAt == nil {
		t.Errorf("CleanQuotes() = %+v", got)
	}
	if err := realtime.CheckQuotes(got, now); err != nil {
		t.Errorf("clean quotes: %v", err)
	}
}
