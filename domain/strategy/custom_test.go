package strategy_test

import (
	"errors"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

func chainOf(expiry time.Time) []market.OptionQuote {
	quote := func(ticker string, kind pricing.Kind, strike, price float64, valued bool) market.OptionQuote {
		o := market.OptionQuote{Ticker: ticker, Underlying: "ABCD4", Date: friday, Expiry: expiry, Kind: kind, Strike: strike, Close: price}
		if valued {
			o.Valuation = &market.Valuation{Volatility: 0.3, Greeks: pricing.Greeks{Delta: 0.5, Gamma: 0.1, Theta: -0.02, Vega: 0.05}}
		}
		return o
	}
	return []market.OptionQuote{
		quote("ABCDA40", pricing.Call, 40, 2, true),
		quote("ABCDA44", pricing.Call, 44, 0.5, true),
		quote("ABCDM38", pricing.Put, 38, 1, false),
	}
}

func TestCompose(t *testing.T) {
	expiry := calendar.Date(2027, 1, 15)
	options := append(chainOf(expiry), market.OptionQuote{Ticker: "ABCDB40", Underlying: "ABCD4", Expiry: calendar.Date(2027, 2, 19), Kind: pricing.Call, Strike: 40, Close: 3})
	order := func(side strategy.Side, ticker string, quantity int) strategy.Order {
		return strategy.Order{Side: side, Ticker: ticker, Quantity: quantity}
	}

	position, got, err := strategy.Compose("ABCD4", 40.5, options, []strategy.Order{order(strategy.Buy, "ABCDA40", 200), order(strategy.Sell, "ABCDA44", 100), order(strategy.Buy, "ABCD4", 100)})
	if err != nil || !got.Equal(expiry) {
		t.Fatalf("compose: %v, expiry %v", err, got)
	}
	want := strategy.Position{
		{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "ABCDA40", Strike: 40, Price: 2, Quantity: 200},
		{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDA44", Strike: 44, Price: 0.5, Quantity: 100},
		{Side: strategy.Buy, Instrument: strategy.Stock, Ticker: "ABCD4", Price: 40.5, Quantity: 100},
	}
	for i := range want {
		if position[i] != want[i] {
			t.Errorf("leg %d = %+v, want %+v", i, position[i], want[i])
		}
	}

	five := []strategy.Order{order("buy", "ABCDA40", 1), order("buy", "ABCDA44", 1), order("buy", "ABCDM38", 1), order("buy", "ABCD4", 1), order("sell", "ABCDB40", 1)}
	for name, tt := range map[string]struct {
		orders []strategy.Order
		want   error
	}{
		"no legs":         {nil, strategy.ErrInvalidLegs},
		"five legs":       {five, strategy.ErrInvalidLegs},
		"the share alone": {[]strategy.Order{order("buy", "ABCD4", 100)}, strategy.ErrInvalidLegs},
		"twice a ticker":  {[]strategy.Order{order("buy", "ABCDA40", 100), order("sell", "ABCDA40", 100)}, strategy.ErrInvalidLegs},
		"no quantity":     {[]strategy.Order{order("buy", "ABCDA40", 0)}, strategy.ErrInvalidLegs},
		"huge quantity":   {[]strategy.Order{order("buy", "ABCDA40", 100_000_001)}, strategy.ErrInvalidLegs},
		"odd side":        {[]strategy.Order{order("hold", "ABCDA40", 100)}, strategy.ErrInvalidLegs},
		"unknown option":  {[]strategy.Order{order("buy", "PETRA40", 100)}, strategy.ErrInvalidLegs},
		"two expiries":    {[]strategy.Order{order("buy", "ABCDA40", 100), order("sell", "ABCDB40", 100)}, strategy.ErrMixedExpiries},
	} {
		if _, _, err := strategy.Compose("ABCD4", 40.5, options, tt.orders); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
	}
}

func TestEvaluate(t *testing.T) {
	expiry := calendar.Date(2027, 1, 15)
	options := chainOf(expiry)
	position, _, err := strategy.Compose("ABCD4", 40, options, []strategy.Order{{Side: strategy.Buy, Ticker: "ABCDA40", Quantity: 100}, {Side: strategy.Sell, Ticker: "ABCDA44", Quantity: 100}})
	if err != nil {
		t.Fatal(err)
	}
	prices := &pricing.Distribution{Spot: 40, Years: 20.0 / 252, Rate: 0.13, Volatility: 0.3}
	e := strategy.Evaluate(position, options, prices)
	if !near(e.Cost, 150) || e.MaxProfit == nil || !near(*e.MaxProfit, 250) || e.MaxLoss == nil || !near(*e.MaxLoss, 150) {
		t.Errorf("cost %v, profit %v, loss %v", e.Cost, e.MaxProfit, e.MaxLoss)
	}
	if e.Greeks == nil || !near(e.Greeks.Delta, 0) || e.Probability == nil || !near(*e.Probability, prices.ProbabilityAbove(41.5)) {
		t.Errorf("greeks %+v, probability %v", e.Greeks, e.Probability)
	}

	// A put without a valuation leaves the Greeks unknown; no volatility leaves the probability unknown.
	position, _, _ = strategy.Compose("ABCD4", 40, options, []strategy.Order{{Side: strategy.Sell, Ticker: "ABCDM38", Quantity: 100}})
	e = strategy.Evaluate(position, options, nil)
	if e.Greeks != nil || e.Probability != nil || e.MaxLoss != nil && !near(*e.MaxLoss, 3700) {
		t.Errorf("greeks %+v, probability %v, loss %v", e.Greeks, e.Probability, e.MaxLoss)
	}
}

func TestPerUnit(t *testing.T) {
	position := strategy.Position{
		{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "A", Strike: 40, Price: 2, Quantity: 200},
		{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "B", Strike: 44, Price: 0.5, Quantity: 100},
	}
	unit, units := strategy.PerUnit(position)
	if units != 100 || unit[0].Quantity != 2 || unit[1].Quantity != 1 || position[0].Quantity != 200 {
		t.Errorf("per unit = %+v, %d", unit, units)
	}
	if !near(unit.Cost()*float64(units), position.Cost()) {
		t.Errorf("cost %v × %d, want %v", unit.Cost(), units, position.Cost())
	}
	if _, units := strategy.PerUnit(strategy.Position{{Quantity: 7}, {Quantity: 3}}); units != 1 {
		t.Errorf("prime quantities: %d units", units)
	}
}
