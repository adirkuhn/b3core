package strategy_test

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

var (
	exitFrom   = calendar.Date(2026, 12, 30)
	exitExpiry = calendar.Date(2027, 1, 15)
)

func monsterSlide() strategy.Position {
	leg := func(side strategy.Side, strike, price float64, quantity int) strategy.Leg {
		return strategy.Leg{Side: side, Instrument: strategy.Call, Strike: strike, Price: price, Quantity: quantity}
	}
	return strategy.Position{leg(strategy.Sell, 168, 1.78, 1), leg(strategy.Buy, 174, 0.38, 10),
		leg(strategy.Sell, 176, 0.22, 10), leg(strategy.Buy, 181, 0.08, 1)}
}

func exitOf(p strategy.Position, day time.Time) strategy.Exit {
	return strategy.Exit{Legs: p, Spot: 164.5, From: exitFrom, Day: day, Expiry: exitExpiry, Selic: 0.1475,
		Charges: strategy.DefaultRules.Fees.For(strategy.MonsterSlide)}
}

func pointAt(t *testing.T, points []strategy.ExitPoint, price float64) strategy.ExitPoint {
	t.Helper()
	i := slices.IndexFunc(points, func(p strategy.ExitPoint) bool { return near(p.Price, price) })
	if i < 0 {
		t.Fatalf("no point at %v", price)
	}
	return points[i]
}

func TestAnExitTodayAtThePriceOfTheEntryGainsNothing(t *testing.T) {
	points, unpriced := exitOf(monsterSlide(), exitFrom).Simulate()
	if len(unpriced) != 0 {
		t.Fatalf("unpriced legs %v", unpriced)
	}
	at := pointAt(t, points, 164.5)
	if math.Abs(at.Profit) > 1e-6 {
		t.Errorf("profit %v, want 0", at.Profit)
	}
	for i, want := range []float64{1.78, 0.38, 0.22, 0.08} {
		if math.Abs(at.Values[i]-want) > 1e-6 {
			t.Errorf("leg %d is worth %v, want its price %v", i, at.Values[i], want)
		}
	}
}

func TestAnExitOnTheExpiryIsTheResultAtExpiry(t *testing.T) {
	p := monsterSlide()
	points, _ := exitOf(p, exitExpiry).Simulate()
	for _, point := range points {
		if !near(point.Profit, p.ProfitAt(point.Price)) || !near(point.AtExpiry, point.Profit) {
			t.Fatalf("at %v: %+v, want %v", point.Price, point, p.ProfitAt(point.Price))
		}
	}
	// 50 units: the card tells 605.00 less fees of 55.55.
	if at := pointAt(t, points, 176); !near(at.Profit*50, 605) || math.Abs(at.Fees*50-55.55) > 0.01 {
		t.Errorf("at 176: %v with fees %v", at.Profit*50, at.Fees*50)
	}
}

func TestAnExitBeforeTheExpiryIsValuedInThePricingModel(t *testing.T) {
	points, _ := exitOf(monsterSlide(), calendar.Date(2027, 1, 8)).Simulate()
	at := pointAt(t, points, 176)
	// Worked out apart from this code, from the same premiums.
	for i, want := range []float64{8.58, 3.52, 2.33, 0.74} {
		if math.Abs(at.Values[i]-want) > 0.01 {
			t.Errorf("leg %d is worth %.3f, want %.2f", i, at.Values[i], want)
		}
	}
	if math.Abs(at.Profit*50-208) > 1 || !near(at.AtExpiry*50, 605) {
		t.Errorf("profit %v and %v at expiry", at.Profit*50, at.AtExpiry*50)
	}
	// Nothing is exercised, so only the premiums pay fees.
	if math.Abs(at.Fees*50-5.07) > 0.02 {
		t.Errorf("fees %v, want about 5.07", at.Fees*50)
	}
}

func TestAnExitTellsTheLegsItCannotPrice(t *testing.T) {
	// Below its intrinsic value a call has no implied volatility.
	p := strategy.Position{option(strategy.Buy, strategy.Call, 150, 10), option(strategy.Sell, strategy.Call, 168, 1.78)}
	points, unpriced := exitOf(p, calendar.Date(2027, 1, 8)).Simulate()
	if len(points) != 0 || !slices.Equal(unpriced, []int{0}) {
		t.Errorf("%d points, unpriced %v", len(points), unpriced)
	}
	// At the expiry it is worth its intrinsic value, whatever it cost.
	points, unpriced = exitOf(p, exitExpiry).Simulate()
	if len(points) == 0 || len(unpriced) != 0 {
		t.Errorf("at the expiry: %d points, unpriced %v", len(points), unpriced)
	}
}

func TestAnExitValuesSharesAndLaterLegs(t *testing.T) {
	later := calendar.Date(2027, 2, 19)
	years := func(from, to time.Time) float64 {
		return float64(calendar.SessionsBetween(from, to)) / pricing.SessionsPerYear
	}
	model := pricing.Option{Kind: pricing.Put, Spot: 164.5, Strike: 165, Years: years(exitFrom, later), Rate: pricing.ContinuousRate(0.1475)}
	put := option(strategy.Buy, strategy.Put, 165, model.Price(0.22))
	put.Later = &strategy.Later{Expiry: later, Years: years(exitExpiry, later), Volatility: 0.22, Rate: model.Rate}
	p := strategy.Position{{Side: strategy.Buy, Instrument: strategy.Stock, Price: 164.5, Quantity: 1}, put,
		option(strategy.Sell, strategy.Call, 168, 1.78)}
	points, unpriced := exitOf(p, exitExpiry).Simulate()
	if len(unpriced) != 0 {
		t.Fatalf("unpriced %v", unpriced)
	}
	for _, at := range []float64{164.5, 165, 168} {
		if got := pointAt(t, points, at); got.Values[0] != got.Price || math.Abs(got.Profit-p.ProfitAt(at)) > 1e-6 {
			t.Errorf("at %v: %+v, want %v", at, got, p.ProfitAt(at))
		}
	}
}

func TestThePricesOfAnExitAreFewRoundAndHoldTheStrikes(t *testing.T) {
	for _, spot := range []float64{0.35, 4.27, 40, 164.5, 1250.4} {
		p := strategy.Position{option(strategy.Buy, strategy.Call, spot*1.03, spot/50), option(strategy.Sell, strategy.Put, spot*0.9, spot/50)}
		prices := strategy.ExitPrices(p, spot)
		if len(prices) < 10 || len(prices) > strategy.MaxExitPrices || !slices.IsSorted(prices) || prices[0] <= 0 {
			t.Errorf("%v: %d prices from %v", spot, len(prices), prices[0])
		}
		for _, want := range []float64{spot, p[0].Strike, p[1].Strike} {
			if !slices.ContainsFunc(prices, func(x float64) bool { return near(x, want) }) {
				t.Errorf("%v: no price at %v", spot, want)
			}
		}
	}
}

func TestTheDaysOfAnExitAreTheSessionsUntilTheExpiry(t *testing.T) {
	days := exitOf(monsterSlide(), exitExpiry).Days()
	if len(days) != 11 || !days[0].Equal(exitFrom) || !days[1].Equal(calendar.Date(2027, 1, 4)) || !days[10].Equal(exitExpiry) {
		t.Errorf("days %v", days)
	}
}

func TestAnExitWithNoSessionLeftIsAtItsExpiry(t *testing.T) {
	e := exitOf(monsterSlide(), calendar.Date(2027, 1, 15))
	e.Expiry = calendar.Date(2027, 1, 16) // a Saturday
	points, unpriced := e.Simulate()
	if len(unpriced) != 0 || math.IsNaN(points[0].Profit) || !near(pointAt(t, points, 176).Profit*50, 605) {
		t.Errorf("unpriced %v, first %+v", unpriced, points)
	}
}

// The legs of an exit come from a request, so any numbers within its limits
// must give few points and finite results.
func TestAnExitOfExtremeLegsIsFiniteAndBounded(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	extreme := func() float64 { return math.Pow(10, r.Float64()*18-12) }
	sides, kinds := []strategy.Side{strategy.Buy, strategy.Sell}, []strategy.Instrument{strategy.Call, strategy.Put, strategy.Stock}
	simulated := 0
	for range 3000 {
		e := strategy.Exit{Spot: extreme(), From: exitFrom, Expiry: calendar.SessionsAfter(exitFrom, 1+r.IntN(400)), Selic: r.Float64() * 0.3,
			Charges: strategy.DefaultRules.Fees.For(strategy.Box)}
		e.Day = calendar.SessionsBefore(e.Expiry, r.IntN(2))
		for range 1 + r.IntN(8) {
			e.Legs = append(e.Legs, strategy.Leg{Side: sides[r.IntN(2)], Instrument: kinds[r.IntN(3)], Strike: extreme(),
				Price: extreme(), Quantity: 1 + r.IntN(100_000_000)})
		}
		points, unpriced := e.Simulate()
		if len(points) > strategy.MaxExitPrices || len(points) == 0 && len(unpriced) == 0 {
			t.Fatalf("%d points for %+v", len(points), e)
		}
		if len(points) > 0 {
			simulated++
		}
		for _, p := range points {
			for _, n := range append([]float64{p.Price, p.Profit, p.AtExpiry, p.Fees}, p.Values...) {
				if math.IsNaN(n) || math.IsInf(n, 0) {
					t.Fatalf("%+v for %+v", p, e)
				}
			}
		}
	}
	if simulated < 500 {
		t.Fatalf("only %d exits had points", simulated)
	}
}
