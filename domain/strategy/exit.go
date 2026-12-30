package strategy

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// ErrInvalidExit means that the days of an exit are out of order or too far.
var ErrInvalidExit = errors.New("strategy: invalid exit")

// maxExitYears is how far an option of a simulated exit may expire.
const maxExitYears = 5

// Exit values a position as if it were unwound on a day, before or at its
// expiry. Each option keeps the volatility that its price implies at the
// entry, so an exit at once at the same price gains nothing.
type Exit struct {
	Legs Position
	// Spot is the price of the share when the legs were priced, on From.
	Spot              float64
	From, Day, Expiry time.Time
	// Selic is the yearly rate, such as 0.1365.
	Selic   float64
	Charges Charges
}

// Validate returns ErrInvalidExit unless the days are in order, and
// ErrInvalidLegs unless the legs hold an option and every option a strike.
func (e Exit) Validate() error {
	last := e.From.AddDate(maxExitYears, 0, 0)
	if e.Day.Before(e.From) || e.Expiry.Before(e.Day) || e.Expiry.After(last) {
		return fmt.Errorf("%w: from %s, day %s, expiry %s", ErrInvalidExit, e.From.Format(time.DateOnly), e.Day.Format(time.DateOnly),
			e.Expiry.Format(time.DateOnly))
	}
	options := 0
	for _, l := range e.Legs {
		if l.Instrument == Stock {
			continue
		}
		options++
		if l.Strike <= 0 {
			return fmt.Errorf("%w: an option without a strike", ErrInvalidLegs)
		}
		if l.Later != nil && (!l.Later.Expiry.After(e.Expiry) || l.Later.Expiry.After(last)) {
			return fmt.Errorf("%w: a leg expires on %s", ErrInvalidExit, l.Later.Expiry.Format(time.DateOnly))
		}
	}
	if options == 0 {
		return fmt.Errorf("%w: no option", ErrInvalidLegs)
	}
	return nil
}

// ExitPoint is an exit at a price of the share. Profit, AtExpiry and Fees are
// per unit of the position, and Values are per share or option of each leg.
type ExitPoint struct {
	Price  float64
	Values []float64
	Profit float64
	// AtExpiry is the profit at the same price on the expiry instead.
	AtExpiry float64
	// Fees are those of the entry and of trading back or, on the expiry, of
	// the exercise. Profits do not take them away.
	Fees float64
}

// MaxExitPrices bounds the prices an exit is valued at.
const MaxExitPrices = 180

const (
	// exitSteps is how many steps, at most, the range of prices is cut in.
	exitSteps = 150
	// exitRoom is how far beyond the strikes the prices go, as a share of the spot.
	exitRoom  = 0.1
	leastTick = 0.01
)

// ExitPrices are round prices around the spot and the strikes, with the spot
// and every strike among them.
func ExitPrices(p Position, spot float64) []float64 {
	exact := []float64{spot}
	for _, l := range p {
		if l.Instrument != Stock {
			exact = append(exact, l.Strike)
		}
	}
	low, high := slices.Min(exact)-exitRoom*spot, slices.Max(exact)+exitRoom*spot
	step := roundStep((high - low) / exitSteps)
	prices := slices.Clone(exact)
	for n := math.Max(1, math.Ceil(low/step)); n*step <= high; n++ {
		at := math.Round(n*step*100) / 100
		if !slices.ContainsFunc(exact, func(x float64) bool { return math.Abs(x-at) < leastTick/2 }) {
			prices = append(prices, at)
		}
	}
	slices.Sort(prices)
	return slices.Compact(prices)
}

// roundStep is the least of 1, 2 and 5 times a power of ten that is not
// smaller than a step, and at least a cent.
func roundStep(least float64) float64 {
	least = math.Max(least, leastTick)
	power := math.Pow(10, math.Floor(math.Log10(least)+1e-9))
	for _, n := range []float64{1, 2, 5} {
		if n*power >= least-1e-9 {
			return n * power
		}
	}
	return 10 * power
}

// Days are the day of the entry and the sessions after it until the expiry.
func (e Exit) Days() []time.Time {
	days := []time.Time{e.From}
	for d := calendar.NextSession(e.From); !d.After(e.Expiry); d = calendar.NextSession(d) {
		days = append(days, d)
	}
	return days
}

// Simulate values the exit at each of ExitPrices. An option without an
// implied volatility cannot be valued before its expiry: then there are no
// points, and unpriced holds the position of each such leg.
func (e Exit) Simulate() (points []ExitPoint, unpriced []int) {
	volatilities := make([]float64, len(e.Legs))
	for i, l := range e.Legs {
		if !e.alive(l, e.Day) {
			continue
		}
		volatility, ok := e.option(l, e.Spot, e.From).ImpliedVolatility(l.Price)
		if !ok {
			unpriced = append(unpriced, i)
			continue
		}
		volatilities[i] = volatility
	}
	if len(unpriced) > 0 {
		return nil, unpriced
	}
	for _, price := range ExitPrices(e.Legs, e.Spot) {
		values := e.values(volatilities, price, e.Day)
		point := ExitPoint{Price: price, Values: values, Profit: e.profit(values),
			AtExpiry: e.profit(e.values(volatilities, price, e.Expiry))}
		if calendar.SessionsBetween(e.Day, e.Expiry) > 0 {
			point.Fees = e.Charges.Entry(e.Legs) + e.Charges.Closing(e.Legs, values)
		} else {
			point.Fees = e.Charges.Around(e.Legs, price)
		}
		points = append(points, point)
	}
	return points, nil
}

func (e Exit) profit(values []float64) float64 {
	profit := -e.Legs.Cost()
	for i, l := range e.Legs {
		profit += l.sign() * values[i]
	}
	return profit
}

func (e Exit) values(volatilities []float64, price float64, day time.Time) []float64 {
	values := make([]float64, len(e.Legs))
	for i, l := range e.Legs {
		if e.alive(l, day) {
			values[i] = e.option(l, price, day).Price(volatilities[i])
			continue
		}
		l.Later = nil
		values[i] = l.valueAt(price)
	}
	return values
}

// alive tells an option that still has a session of time value after a day.
func (e Exit) alive(l Leg, day time.Time) bool {
	return l.Instrument != Stock && calendar.SessionsBetween(day, e.expiryOf(l)) > 0
}

func (e Exit) expiryOf(l Leg) time.Time {
	if l.Later != nil {
		return l.Later.Expiry
	}
	return e.Expiry
}

func (e Exit) option(l Leg, spot float64, day time.Time) pricing.Option {
	kind := pricing.Call
	if l.Instrument == Put {
		kind = pricing.Put
	}
	return pricing.Option{Kind: kind, Spot: spot, Strike: l.Strike, Rate: pricing.ContinuousRate(e.Selic),
		Years: float64(calendar.SessionsBetween(day, e.expiryOf(l))) / pricing.SessionsPerYear}
}
