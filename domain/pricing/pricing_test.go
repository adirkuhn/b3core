package pricing_test

import (
	"math"
	"testing"

	"github.com/adirkuhn/b3core/domain/pricing"
)

func near(t *testing.T, name string, got, want, tolerance float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > tolerance {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

// Both examples are from Hull, Options, Futures, and Other Derivatives.
func TestTextbookValues(t *testing.T) {
	o := pricing.Option{Kind: pricing.Call, Spot: 42, Strike: 40, Years: 0.5, Rate: 0.1}
	near(t, "call", o.Price(0.2), 4.76, 0.005)
	o.Kind = pricing.Put
	near(t, "put", o.Price(0.2), 0.81, 0.005)

	g := pricing.Option{Kind: pricing.Call, Spot: 49, Strike: 50, Years: 0.3846, Rate: 0.05}.Greeks(0.2)
	near(t, "delta", g.Delta, 0.522, 0.0005)
	near(t, "gamma", g.Gamma, 0.066, 0.0005)
	near(t, "vega per point", g.Vega, 0.121, 0.0005)
	near(t, "theta per session", g.Theta, -4.31/252, 0.0001)
}

func TestImpliedVolatilityRoundTrip(t *testing.T) {
	for _, kind := range []pricing.Kind{pricing.Call, pricing.Put} {
		for _, strike := range []float64{30, 38, 40, 42, 55} {
			for _, years := range []float64{1.0 / 252, 21.0 / 252, 1} {
				for _, sigma := range []float64{0.1, 0.35, 1.2, 3} {
					o := pricing.Option{Kind: kind, Spot: 40, Strike: strike, Years: years, Rate: 0.128}
					price := o.Price(sigma)
					got, ok := o.ImpliedVolatility(price)
					if vega := o.Greeks(sigma).Vega; vega < 1e-4 {
						continue // the price says nothing about the volatility
					}
					if !ok || math.Abs(got-sigma) > 1e-4 {
						t.Errorf("%+v at %v: got %v, %v", o, sigma, got, ok)
					}
				}
			}
		}
	}
}

func TestNoVolatilityOutsideTheBounds(t *testing.T) {
	call := pricing.Option{Kind: pricing.Call, Spot: 40, Strike: 30, Years: 0.1, Rate: 0.12}
	put := pricing.Option{Kind: pricing.Put, Spot: 40, Strike: 30, Years: 0.1, Rate: 0.12}
	for name, tt := range map[string]struct {
		o     pricing.Option
		price float64
	}{
		"below intrinsic": {call, 9.9}, "above spot": {call, 40.1}, "zero": {put, 0}, "above strike": {put, 30},
		"negative": {put, -1}, "not a number": {call, math.NaN()},
		"expired": {pricing.Option{Kind: pricing.Call, Spot: 40, Strike: 30, Rate: 0.12}, 10},
		"no spot": {pricing.Option{Kind: pricing.Call, Strike: 30, Years: 0.1}, 1},
	} {
		if sigma, ok := tt.o.ImpliedVolatility(tt.price); ok {
			t.Errorf("%s: volatility %v", name, sigma)
		}
	}
}

func TestProbabilityAbove(t *testing.T) {
	o := pricing.Distribution{Spot: 40, Years: 0.25, Rate: 0.1, Volatility: 0.3}
	near(t, "far below", o.ProbabilityAbove(1), 1, 1e-9)
	near(t, "far above", o.ProbabilityAbove(4000), 0, 1e-9)
	median := 40 * math.Exp((0.1-0.3*0.3/2)*0.25)
	near(t, "median", o.ProbabilityAbove(median), 0.5, 1e-9)
	near(t, "no level", o.ProbabilityAbove(0), 1, 0)
}

func TestContinuousRate(t *testing.T) {
	near(t, "rate", pricing.ContinuousRate(0.1365), math.Log(1.1365), 1e-12)
}

func TestRank(t *testing.T) {
	history := make([]float64, 0, 300)
	for i := range 300 {
		history = append(history, float64(i)) // the first 48 are too old
	}
	if got, ok := pricing.Rank(append(history, 174)); !ok || got.Sessions != 252 || math.Abs(got.Value-(174.0-49)/(299-49)) > 1e-9 {
		t.Errorf("Rank() = %+v, %v", got, ok)
	}
	if got, _ := pricing.Rank(append(history, 174)); math.Abs(got.Percentile-125.0/251) > 1e-9 {
		t.Errorf("Percentile = %v, want 125 of 251 earlier sessions below", got.Percentile)
	}
	if _, ok := pricing.Rank(history[:19]); ok {
		t.Error("19 sessions are too few")
	}
	if _, ok := pricing.Rank(make([]float64, 50)); ok {
		t.Error("a constant history has no rank")
	}
}

// TestPercentileIgnoresASpike: one spike makes the rank low while most of the
// past was cheaper, which the percentile tells.
func TestPercentileIgnoresASpike(t *testing.T) {
	history := make([]float64, 100)
	for i := range history {
		history[i] = 0.20
	}
	history[50] = 0.80
	got, ok := pricing.Rank(append(history, 0.25))
	if !ok || math.Abs(got.Value-0.05/0.60) > 1e-9 || math.Abs(got.Percentile-99.0/100) > 1e-9 {
		t.Errorf("Rank() = %+v, %v", got, ok)
	}
}

// TestExpected integrates a payoff over the log-normal distribution: the
// mean price grows at the rate, and a call is worth its discounted payoff.
func TestExpected(t *testing.T) {
	d := pricing.Distribution{Spot: 40, Years: 0.25, Rate: 0.1, Volatility: 0.3}
	if got, want := d.Expected(func(p float64) float64 { return p }), 40*math.Exp(0.025); math.Abs(got-want) > 0.01 {
		t.Errorf("mean = %v, want %v", got, want)
	}
	call := pricing.Option{Kind: pricing.Call, Spot: 40, Strike: 42, Years: 0.25, Rate: 0.1}
	want := call.Price(0.3) * math.Exp(0.025)
	if got := d.Expected(func(p float64) float64 { return math.Max(p-42, 0) }); math.Abs(got-want) > 0.01 {
		t.Errorf("call payoff = %v, want %v", got, want)
	}
	if got := d.Expected(func(float64) float64 { return 1 }); math.Abs(got-1) > 1e-9 {
		t.Errorf("total = %v", got)
	}
}
