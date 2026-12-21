package strategy

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

var (
	// ErrInvalidLegs means a strategy built by hand has no option, more than
	// four legs, a ticker twice, a quantity out of range or an unknown ticker.
	ErrInvalidLegs = errors.New("strategy: invalid legs")
	// ErrMixedExpiries means the options of a strategy expire on different days.
	ErrMixedExpiries = errors.New("strategy: the options expire on different days")
	// ErrNoChart means the history of an asset is too short to record a
	// strategy with the situation it was built in.
	ErrNoChart = errors.New("strategy: too little history to read the chart")
	// ErrTooManyStrategies means MaxCustomPerDay is reached.
	ErrTooManyStrategies = errors.New("strategy: too many strategies saved for this asset today")
)

// Limits of a strategy built by hand.
const (
	MaxLegs     = 4
	MaxQuantity = 100_000_000
	// MaxCustomPerDay bounds the strategies a user saves on one asset in one session.
	MaxCustomPerDay = 50
)

// Order is a leg as somebody asks for it: a ticker, a side and a quantity.
type Order struct {
	Side     Side
	Ticker   string
	Quantity int
}

// Compose prices the orders at the last session: the share at its close and
// each option at its last trade. It returns the expiry of the options.
func Compose(share string, spot float64, options []market.OptionQuote, orders []Order) (Position, time.Time, error) {
	if len(orders) == 0 || len(orders) > MaxLegs {
		return nil, time.Time{}, fmt.Errorf("%w: %d legs", ErrInvalidLegs, len(orders))
	}
	byTicker := make(map[string]market.OptionQuote, len(options))
	for _, o := range options {
		byTicker[o.Ticker] = o
	}
	var expiry time.Time
	position := make(Position, 0, len(orders))
	seen := make(map[string]bool, len(orders))
	for _, order := range orders {
		if seen[order.Ticker] || order.Quantity < 1 || order.Quantity > MaxQuantity || order.Side != Buy && order.Side != Sell {
			return nil, time.Time{}, fmt.Errorf("%w: %s", ErrInvalidLegs, order.Ticker)
		}
		seen[order.Ticker] = true
		if order.Ticker == share {
			position = append(position, Leg{Side: order.Side, Instrument: Stock, Ticker: share, Price: spot, Quantity: order.Quantity})
			continue
		}
		o, ok := byTicker[order.Ticker]
		if !ok {
			return nil, time.Time{}, fmt.Errorf("%w: unknown %s", ErrInvalidLegs, order.Ticker)
		}
		if !expiry.IsZero() && !o.Expiry.Equal(expiry) {
			return nil, time.Time{}, ErrMixedExpiries
		}
		expiry = o.Expiry
		l := leg(order.Side, o)
		l.Quantity = order.Quantity
		position = append(position, l)
	}
	if expiry.IsZero() {
		return nil, time.Time{}, fmt.Errorf("%w: no option", ErrInvalidLegs)
	}
	return position, expiry, nil
}

// Evaluation is what a position costs and risks at expiry. Each pointer is
// nil when it is unknown or has no limit.
type Evaluation struct {
	Cost        float64
	MaxProfit   *float64
	MaxLoss     *float64
	Breakevens  []float64
	Greeks      *pricing.Greeks
	Probability *float64
}

// Evaluate measures a position. The probability of a profit needs the
// distribution of prices at expiry, and the Greeks a valuation of each option.
func Evaluate(p Position, options []market.OptionQuote, prices *pricing.Distribution) Evaluation {
	e := Evaluation{Cost: p.Cost(), Breakevens: p.Breakevens()}
	if profit, limited := p.MaxProfit(); limited {
		e.MaxProfit = &profit
	}
	if loss, limited := p.MaxLoss(); limited {
		e.MaxLoss = &loss
	}
	valuations := make(map[string]pricing.Greeks, len(options))
	for _, o := range options {
		if o.Valuation != nil {
			valuations[o.Ticker] = o.Valuation.Greeks
		}
	}
	if g, ok := p.Greeks(valuations); ok {
		e.Greeks = &g
	}
	if prices != nil {
		probability := p.ProbabilityOfProfit(*prices)
		e.Probability = &probability
	}
	return e
}

// PerUnit divides the quantities by their greatest common divisor, so that a
// position is recorded like a suggestion: legs per unit, and a number of units.
func PerUnit(p Position) (Position, int) {
	units := 0
	for _, l := range p {
		units = gcd(units, l.Quantity)
	}
	unit := slices.Clone(p)
	for i := range unit {
		unit[i].Quantity /= units
	}
	return unit, units
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
