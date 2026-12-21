package strategy

import (
	"math"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// Limits for the choice of options.
const (
	nearestExpiry  = 10
	typicalExpiry  = 21
	farthestExpiry = 45
	minTrades      = 5
	// deltaTolerance is how far the delta of an option may be from the wanted one.
	deltaTolerance = 0.12
)

// Bracket groups values of the IV Rank.
type Bracket string

// The brackets.
const (
	Low     Bracket = "low"
	Middle  Bracket = "middle"
	High    Bracket = "high"
	Unknown Bracket = "unknown"
)

// BracketOf returns Unknown without a rank.
func BracketOf(rank *pricing.VolatilityRank) Bracket {
	switch {
	case rank == nil:
		return Unknown
	case rank.Value < 1.0/3:
		return Low
	case rank.Value < 2.0/3:
		return Middle
	default:
		return High
	}
}

// Season groups days that are special in the same way.
type Season string

// The seasons. When several fit, the first one counts.
const (
	Carnival   Season = "carnival"
	YearEnd    Season = "year_end"
	CopomWeek  Season = "copom_week"
	ExpiryWeek Season = "expiry_week"
	Ordinary   Season = "ordinary"
)

const week = 5

// SeasonOf returns the season of a day.
func SeasonOf(c calendar.Context) Season {
	switch {
	case c.Carnival:
		return Carnival
	case c.YearEnd:
		return YearEnd
	case c.CopomKnown && c.SessionsToCopom <= week:
		return CopomWeek
	case c.SessionsToExpiry <= week:
		return ExpiryWeek
	default:
		return Ordinary
	}
}

// Situation is what is known about an asset after a session.
type Situation struct {
	Spot       float64
	Chart      chart.Analysis
	Rank       *pricing.VolatilityRank
	Volatility float64
	Calendar   calendar.Context
	// Selic is the yearly rate, such as 0.1365.
	Selic float64
	// Options are all options of the asset that were traded in the session.
	Options []market.OptionQuote
}

// Suggest returns the positions that fit, if any.
func Suggest(s Situation) []Idea {
	m, ok := newMenu(s)
	if !ok {
		return nil
	}
	var ideas []Idea
	for _, structure := range structuresFor(s, m.sessions) {
		legs, ok := m.build(structure)
		if !ok || !plausible(legs) {
			continue
		}
		ideas = append(ideas, Idea{
			Structure: structure, Expiry: m.expiry, Legs: legs, Levels: levelsOf(structure, legs, s),
			ProbChart: s.Chart.Score,
			ProbTheoretical: legs.ProbabilityOfProfit(pricing.Distribution{Spot: s.Spot, Volatility: s.Volatility,
				Years: float64(m.sessions) / pricing.SessionsPerYear, Rate: pricing.ContinuousRate(s.Selic)}),
		})
	}
	return ideas
}

func structuresFor(s Situation, sessionsToExpiry int) []Structure {
	bracket := BracketOf(s.Rank)
	switch s.Chart.Regime {
	case chart.Uptrend, chart.BullishReversal:
		switch bracket {
		case Low:
			return []Structure{BullCallSpread}
		case High:
			return []Structure{BullPutSpread, CoveredCall}
		default:
			return []Structure{BullCallSpread, CoveredCall}
		}
	case chart.Downtrend, chart.BearishReversal:
		if bracket == High {
			return []Structure{BearCallSpread, Collar}
		}
		return []Structure{BearPutSpread, Collar}
	default:
		switch {
		case bracket == Middle || bracket == High:
			return []Structure{IronCondor, CoveredCall}
		case bracket == Low && s.Calendar.CopomKnown && s.Calendar.SessionsToCopom < sessionsToExpiry:
			return []Structure{LongStraddle}
		default:
			return nil
		}
	}
}

// plausible refuses positions without risk or without reward. They appear when
// the last trades of the legs took place at different times.
func plausible(p Position) bool {
	loss, limited := p.MaxLoss()
	if !limited || loss <= 0 {
		return false
	}
	profit, limited := p.MaxProfit()
	return !limited || profit > 0
}

// menu contains the options of one expiry that can be used.
type menu struct {
	expiry   time.Time
	sessions int
	spot     float64
	stock    Leg
	options  []market.OptionQuote
}

func newMenu(s Situation) (menu, bool) {
	m := menu{spot: s.Spot}
	distance := math.MaxInt
	for _, o := range s.Options {
		if o.Valuation == nil || o.Trades < minTrades {
			continue
		}
		n := calendar.SessionsBetween(o.Date, o.Expiry)
		if n < nearestExpiry || n > farthestExpiry {
			continue
		}
		d := max(n-typicalExpiry, typicalExpiry-n)
		if d < distance || d == distance && o.Expiry.Before(m.expiry) {
			distance, m.expiry, m.sessions, m.options = d, o.Expiry, n, nil
		}
		if o.Expiry.Equal(m.expiry) {
			m.options = append(m.options, o)
			m.stock = Leg{Side: Buy, Instrument: Stock, Ticker: o.Underlying, Price: s.Spot, Quantity: 1}
		}
	}
	return m, len(m.options) > 0
}

// find returns the option whose delta is closest to the wanted one and whose
// strike is strictly between the bounds.
func (m menu) find(side Side, kind pricing.Kind, delta, above, below float64) (Leg, bool) {
	best, found := market.OptionQuote{}, false
	distance := deltaTolerance
	for _, o := range m.options {
		if o.Kind != kind || o.Strike <= above || o.Strike >= below {
			continue
		}
		if d := math.Abs(math.Abs(o.Valuation.Delta) - delta); d <= distance {
			best, found, distance = o, true, d
		}
	}
	return leg(side, best), found
}

func leg(side Side, o market.OptionQuote) Leg {
	instrument := Call
	if o.Kind == pricing.Put {
		instrument = Put
	}
	return Leg{Side: side, Instrument: instrument, Ticker: o.Ticker, Strike: o.Strike, Price: o.Close, Quantity: 1}
}

func (m menu) build(structure Structure) (Position, bool) {
	highest := math.Inf(1)
	switch structure {
	case BullCallSpread:
		return m.pair(pricing.Call, 0.55, 0.30)
	case BearPutSpread:
		return m.pair(pricing.Put, 0.55, 0.30)
	case BullPutSpread:
		return m.credit(pricing.Put, 0.30, 0.15)
	case BearCallSpread:
		return m.credit(pricing.Call, 0.30, 0.15)
	case IronCondor:
		puts, ok1 := m.credit(pricing.Put, 0.22, 0.10)
		calls, ok2 := m.credit(pricing.Call, 0.22, 0.10)
		return append(puts, calls...), ok1 && ok2
	case CoveredCall:
		call, ok := m.find(Sell, pricing.Call, 0.30, m.spot, highest)
		return Position{m.stock, call}, ok
	case Collar:
		put, ok1 := m.find(Buy, pricing.Put, 0.30, 0, m.spot)
		call, ok2 := m.find(Sell, pricing.Call, 0.30, m.spot, highest)
		return Position{m.stock, put, call}, ok1 && ok2
	case LongStraddle:
		call, ok1 := m.find(Buy, pricing.Call, 0.50, 0, highest)
		put, ok2 := m.find(Buy, pricing.Put, 0.50, math.Nextafter(call.Strike, 0), math.Nextafter(call.Strike, highest))
		return Position{call, put}, ok1 && ok2
	}
	return nil, false
}

// pair buys the option closer to the money and sells the other one.
func (m menu) pair(kind pricing.Kind, near, far float64) (Position, bool) {
	bought, ok1 := m.find(Buy, kind, near, 0, math.Inf(1))
	sold, ok2 := m.beyond(Sell, kind, far, bought.Strike)
	return Position{bought, sold}, ok1 && ok2
}

// credit sells the option closer to the money and buys the other one.
func (m menu) credit(kind pricing.Kind, near, far float64) (Position, bool) {
	sold, ok1 := m.find(Sell, kind, near, 0, math.Inf(1))
	bought, ok2 := m.beyond(Buy, kind, far, sold.Strike)
	return Position{sold, bought}, ok1 && ok2
}

func (m menu) beyond(side Side, kind pricing.Kind, delta, strike float64) (Leg, bool) {
	if kind == pricing.Put {
		return m.find(side, kind, delta, 0, strike)
	}
	return m.find(side, kind, delta, strike, math.Inf(1))
}

// levelsOf places stop and target on the chart.
func levelsOf(structure Structure, legs Position, s Situation) Levels {
	l := Levels{Entry: s.Spot}
	// The stop goes behind the 20-session level, between one and two usual
	// days (ATR) away: closer would be noise, further too much risk.
	risk, noise := 0.05*s.Spot, 0.0
	if s.Chart.Indicators.ATR != nil {
		risk, noise = 2**s.Chart.Indicators.ATR, *s.Chart.Indicators.ATR
	}
	switch structure {
	case BullCallSpread, BullPutSpread, CoveredCall:
		if d := s.Spot - s.Chart.Support; d > 0 {
			risk = math.Min(risk, math.Max(d, noise))
		}
		l.StopLower, l.TargetUpper = new(s.Spot-risk), new(s.Spot+2*risk)
	case BearPutSpread, BearCallSpread:
		if d := s.Chart.Resistance - s.Spot; d > 0 {
			risk = math.Min(risk, math.Max(d, noise))
		}
		l.StopUpper, l.TargetLower = new(s.Spot+risk), new(math.Max(s.Spot-2*risk, 0))
	case Collar:
		l.StopLower, l.TargetUpper = new(legs[1].Strike), new(legs[2].Strike)
	case IronCondor:
		l.TargetLower, l.TargetUpper = new(legs[0].Strike), new(legs[2].Strike)
		if b := legs.Breakevens(); len(b) == 2 {
			l.StopLower, l.StopUpper = &b[0], &b[1]
		}
	case LongStraddle:
		if b := legs.Breakevens(); len(b) == 2 {
			l.TargetLower, l.TargetUpper = &b[0], &b[1]
		}
	}
	return l
}
