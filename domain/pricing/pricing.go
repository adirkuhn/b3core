// Package pricing values European options with the Black-Scholes model.
package pricing

import "math"

// SessionsPerYear converts sessions to years, as is usual in Brazil.
const SessionsPerYear = 252

// Kind is the right that an option gives.
type Kind string

// The kinds of options.
const (
	Call Kind = "call"
	Put  Kind = "put"
)

// Option contains what is known about an option apart from its volatility.
type Option struct {
	Kind   Kind
	Spot   float64
	Strike float64
	Years  float64
	// Rate is the risk-free rate with continuous compounding.
	Rate float64
}

// Greeks are the sensitivities of an option price.
type Greeks struct {
	Delta float64
	Gamma float64
	// Theta is the change after one session.
	Theta float64
	// Vega is the change when volatility rises by one percentage point.
	Vega float64
}

// ContinuousRate converts a yearly rate such as 0.1365 for 13.65%.
func ContinuousRate(yearly float64) float64 { return math.Log1p(yearly) }

func cdf(x float64) float64 { return math.Erfc(-x/math.Sqrt2) / 2 }
func pdf(x float64) float64 { return math.Exp(-x*x/2) / math.Sqrt(2*math.Pi) }

func (o Option) d1d2(sigma float64) (d1, d2 float64) {
	deviation := sigma * math.Sqrt(o.Years)
	d1 = (math.Log(o.Spot/o.Strike) + (o.Rate+sigma*sigma/2)*o.Years) / deviation
	return d1, d1 - deviation
}

// Price returns the value at a yearly volatility such as 0.3 for 30%.
func (o Option) Price(sigma float64) float64 {
	d1, d2 := o.d1d2(sigma)
	strike := o.Strike * math.Exp(-o.Rate*o.Years)
	if o.Kind == Put {
		return strike*cdf(-d2) - o.Spot*cdf(-d1)
	}
	return o.Spot*cdf(d1) - strike*cdf(d2)
}

// Greeks returns the sensitivities at a yearly volatility.
func (o Option) Greeks(sigma float64) Greeks {
	d1, d2 := o.d1d2(sigma)
	root := math.Sqrt(o.Years)
	carry := o.Rate * o.Strike * math.Exp(-o.Rate*o.Years)
	decay := -o.Spot * pdf(d1) * sigma / (2 * root)
	g := Greeks{
		Delta: cdf(d1),
		Gamma: pdf(d1) / (o.Spot * sigma * root),
		Theta: (decay - carry*cdf(d2)) / SessionsPerYear,
		Vega:  o.Spot * pdf(d1) * root / 100,
	}
	if o.Kind == Put {
		g.Delta--
		g.Theta = (decay + carry*cdf(-d2)) / SessionsPerYear
	}
	return g
}

const (
	lowestVolatility  = 0.001
	highestVolatility = 10
)

// ImpliedVolatility returns the volatility that explains a price. It returns
// false when there is none, such as for a price below the intrinsic value.
func (o Option) ImpliedVolatility(price float64) (float64, bool) {
	if !(o.Spot > 0 && o.Strike > 0 && o.Years > 0 && price > 0) {
		return 0, false
	}
	low, high := lowestVolatility, float64(highestVolatility)
	if price <= o.Price(low) || price >= o.Price(high) {
		return 0, false
	}
	// Newton-Raphson, and bisection whenever a step leaves the bracket.
	sigma := 0.3
	for range 100 {
		diff := o.Price(sigma) - price
		if math.Abs(diff) < 1e-10 {
			break
		}
		if diff > 0 {
			high = sigma
		} else {
			low = sigma
		}
		next := sigma - diff/(o.Greeks(sigma).Vega*100)
		if !(next > low && next < high) {
			next = (low + high) / 2
		}
		if math.Abs(next-sigma) < 1e-12 {
			break
		}
		sigma = next
	}
	return sigma, true
}

// Distribution is the log-normal distribution of a future price.
type Distribution struct {
	Spot       float64
	Years      float64
	Rate       float64
	Volatility float64
}

// ProbabilityAbove returns the chance that the price ends above a level.
func (d Distribution) ProbabilityAbove(level float64) float64 {
	if level <= 0 {
		return 1
	}
	_, d2 := Option{Spot: d.Spot, Strike: level, Years: d.Years, Rate: d.Rate}.d1d2(d.Volatility)
	return cdf(d2)
}

const (
	rankSessions    = 252
	minRankSessions = 20
)

// VolatilityRank tells how expensive volatility is compared to the past.
type VolatilityRank struct {
	// Value is 0 at the lowest and 1 at the highest volatility of the window.
	Value float64
	// Percentile is the share of the earlier sessions of the window whose
	// volatility was lower. A single spike moves it less than the rank.
	Percentile float64
	Sessions   int
}

// Rank places the last value among those of the last 252 sessions, as IV
// Rank and IV Percentile. It returns
// false when the history is too short or constant.
func Rank(history []float64) (VolatilityRank, bool) {
	if len(history) > rankSessions {
		history = history[len(history)-rankSessions:]
	}
	if len(history) < minRankSessions {
		return VolatilityRank{}, false
	}
	low, high := history[0], history[0]
	for _, v := range history {
		low, high = min(low, v), max(high, v)
	}
	if high == low {
		return VolatilityRank{}, false
	}
	last, earlier := history[len(history)-1], history[:len(history)-1]
	below := 0
	for _, v := range earlier {
		if v < last {
			below++
		}
	}
	return VolatilityRank{Value: (last - low) / (high - low), Percentile: float64(below) / float64(len(earlier)),
		Sessions: len(history)}, true
}

// expectedPoints is how many equally likely prices Expected averages. With
// them a payoff that bends at a strike is within a cent of its integral.
const expectedPoints = 400

// Expected returns the mean of a payoff at the end of the distribution. It
// averages the payoff at the middle quantile of each of expectedPoints
// equally likely slices.
func (d Distribution) Expected(payoff func(price float64) float64) float64 {
	drift := (d.Rate - d.Volatility*d.Volatility/2) * d.Years
	spread := d.Volatility * math.Sqrt(d.Years)
	var sum float64
	for i := range expectedPoints {
		z := normalQuantile((float64(i) + 0.5) / expectedPoints)
		sum += payoff(d.Spot * math.Exp(drift+spread*z))
	}
	return sum / expectedPoints
}

// normalQuantile inverts the standard normal distribution.
func normalQuantile(p float64) float64 { return math.Sqrt2 * math.Erfinv(2*p-1) }
