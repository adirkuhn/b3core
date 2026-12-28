package strategy

import (
	"math"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// Rules are the limits that an admin sets for the suggestions.
type Rules struct {
	// MaxDebitShare is the most a debit spread may cost, as a share of the
	// distance between its strikes. A quarter leaves three to gain for one to lose.
	MaxDebitShare float64
	// DebitMinSessions is the fewest sessions from the entry to the expiry of a
	// debit spread, which loses value slowly so long before it.
	DebitMinSessions int
	// RateMinYield is the least a rate trade must earn to the expiry, as a share
	// of the capital.
	RateMinYield float64
	// Options are cheap while the IV Rank and the IV Percentile are both below
	// these, and only then bought.
	CheapRank, CheapPercentile float64
	// Options are rich while both are at least these, and only then sold.
	RichRank, RichPercentile float64
	// MarginShock is the move of the price, down or up, that the margin
	// estimate of an idea stands.
	MarginShock float64
	// Premium turns on the puts and calls sold about 45 days away by the
	// quality of the company. A backtest over the history runs them anyway.
	Premium bool
	// Fees are the rates of B3 that the returns of an idea are net of.
	Fees Fees
	// Strategies are what an admin chose for each strategy; one left out is
	// on, with its defaults.
	Strategies map[Structure]Config
	// Customs are the strategies admins built that are on.
	Customs []CustomStrategy
}

// DefaultRules apply while no admin has changed them.
var DefaultRules = Rules{MaxDebitShare: 0.25, DebitMinSessions: 30, RateMinYield: 0.02,
	CheapRank: 0.25, CheapPercentile: 0.30, RichRank: 0.50, RichPercentile: 0.50, MarginShock: 0.15,
	// The fees of B3 for an individual.
	Fees: Fees{Option: 0.00134, Stock: 0.0003, Box: 0.00039}}

// Plan says how to manage a position. Prices are per unit of the structure.
type Plan struct {
	// ExitBy is the last session to unwind, so that nothing is exercised.
	ExitBy time.Time
	// MaxCost, TakeProfit and PartialAt are set for debit spreads.
	MaxCost    *float64
	TakeProfit *float64
	// PartialAt is where half the position pays back the cost of the whole.
	PartialAt *float64
	// Trigger is the setup that called for the position, if any.
	Trigger chart.SetupName
	// Protection is how far a rate trade may fall before it loses, as a share
	// of the price of the share.
	Protection *float64
	// Danger is where a call backspread loses most at the expiry: its long
	// strike, the bottom of the valley between its break-evens.
	Danger *float64
	// ProfitAtTarget is what a call backspread, whose profit has no limit,
	// earns at the expiry if the price reaches the target. It is positive: a
	// Boi that would lose at its target is not suggested.
	ProfitAtTarget *float64
	// Roll tells a THL: at the near expiry, sell the call of the next month
	// at the same strike while the price stays in the band.
	Roll bool
	// BuyBack is the price at which the options sold of a premium structure
	// are bought back, 65% of the credit earned.
	BuyBack *float64
	// AnnualRate is the yearly rate a box lends at.
	AnnualRate *float64
	// Margin is the worst loss per unit at the expiry within the shock of
	// the rules: an estimate of the margin to keep, not the one of B3.
	Margin *float64
	// TypicalMove is the move the share usually makes on its results, and
	// PricedMove the one the straddle at the money prices, both as shares of
	// the price; set on what is bought before the results.
	TypicalMove, PricedMove *float64
	// ProfitTarget and StopLoss are what a strategy an admin built takes out
	// as a profit and stands as a loss, per unit; nil when its template sets
	// none.
	ProfitTarget, StopLoss *float64
}

const (
	// debitExitSessions is how long before the expiry a debit spread is
	// unwound: its value then depends on a few cents of the share.
	debitExitSessions = 5
	// backspreadExitSessions keeps a call backspread out of the last weeks,
	// when the price near the long strike costs the most.
	backspreadExitSessions = 10
	takeProfit             = 2
	partialAt              = 1.5
)

func planOf(structure Structure, legs Position, expiry time.Time, rules Rules) Plan {
	p := Plan{ExitBy: calendar.SessionsBefore(expiry, 1)}
	if c, ok := rules.custom(structure); ok {
		t := c.Template
		p.ExitBy = calendar.SessionsBefore(expiry, max(1, t.ExitSessions))
		if profit, limited := legs.MaxProfit(); t.TakeProfit > 0 && limited && profit > 0 {
			p.ProfitTarget = new(t.TakeProfit * profit)
		}
		if loss, limited := legs.MaxLoss(); t.StopLoss > 0 && limited && loss > 0 {
			p.StopLoss = new(t.StopLoss * loss)
		}
		return p
	}
	tune := rules.tuning(structure)
	switch structure {
	case BullCallSpread, BearPutSpread:
		cost := legs.Cost()
		p.ExitBy = calendar.SessionsBefore(expiry, int(tune.of("exit_sessions")))
		p.MaxCost = new(rules.MaxDebitShare * width(legs))
		p.TakeProfit, p.PartialAt = new(tune.of("take_profit")*cost), new(tune.of("partial_at")*cost)
	case RateTrade:
		p.Protection = new(legs[1].Price / legs[0].Price)
	case CallBackspread, PutBackspread:
		p.ExitBy = calendar.SessionsBefore(expiry, int(tune.of("exit_sessions")))
		p.Danger = new(legs[1].Strike)
	case MonsterSlide:
		p.ExitBy = calendar.SessionsBefore(expiry, debitExitSessions)
		p.Danger = new(legs[1].Strike)
	case Sigo, BrokenWingPut, EquityButterfly, CoveredStrangle, CoveredStraddle, Slide, LeveragedFence, Fence, Hexabox, THL, THLMesh, THLStraddle, THLStrangle,
		BoosterVertical, BoosterReverse, DiagonalBooster, HorizontalCallBooster, HorizontalPutBooster,
		ReverseDiagonalBooster, TimeSlide, SlideLeao, ShortStrangle, ShortStraddle:
		// Several legs are unwound together before the expiry, so that none is
		// exercised alone and the fees of exercise are not paid.
		p.ExitBy = calendar.SessionsBefore(expiry, debitExitSessions)
	}
	return p
}

func width(legs Position) float64 { return math.Abs(legs[0].Strike - legs[1].Strike) }

// Returns compare the most a position can earn with its capital and with the
// CDI over the same sessions.
type Returns struct {
	// Capital is what the position ties up per unit: the price paid or, when
	// more, what can be lost.
	Capital float64
	// Max is the largest profit as a share of the capital.
	Max float64
	// PerYear is Max compounded over a year of sessions. It is nil when that
	// is too big to be a number, as for a cheap spread a session from its expiry.
	PerYear *float64
	// CDIPeriod is what the yearly rate earns over the sessions.
	CDIPeriod float64
	// CDIShare is Max as a multiple of CDIPeriod.
	CDIShare float64
	// Fees are the charges of B3 at the price of the largest profit.
	Fees float64
	// MinProfit is the least the position earns at the expiry, net of the
	// fees, when it earns at every price, as a box does.
	MinProfit *float64
}

// ReturnsOf returns false when the profit has no limit, nothing can be earned
// or nothing is tied up. Profits are net of the charges, and the capital
// includes the fees of the entry.
// The yearly rate stands in for the CDI, which follows it closely.
func ReturnsOf(p Position, sessions int, selic float64, charges Charges) (Returns, bool) {
	loss, bounded := p.MaxLoss()
	if !bounded {
		return Returns{}, false
	}
	return returnsOn(p, sessions, selic, charges, loss)
}

// ReturnsOnMargin are the returns of a position whose loss has no limit, on
// the margin it ties up instead.
func ReturnsOnMargin(p Position, sessions int, selic float64, charges Charges, margin float64) (Returns, bool) {
	return returnsOn(p, sessions, selic, charges, margin)
}

func returnsOn(p Position, sessions int, selic float64, charges Charges, loss float64) (Returns, bool) {
	if _, limited := p.MaxProfit(); !limited || sessions <= 0 {
		return Returns{}, false
	}
	profit, worst, fees := math.Inf(-1), math.Inf(1), 0.0
	for _, at := range p.samples() {
		charged := charges.Around(p, at)
		net := p.ProfitAt(at) - charged
		if net > profit {
			profit, fees = net, charged
		}
		worst = math.Min(worst, net)
	}
	capital := math.Max(p.Cost()+charges.Entry(p), loss)
	if profit <= 0 || capital <= 0 {
		return Returns{}, false
	}
	r := Returns{Capital: capital, Max: profit / capital, Fees: fees}
	if worst > 0 {
		r.MinProfit = &worst
	}
	years := float64(sessions) / pricing.SessionsPerYear
	if perYear := math.Pow(1+r.Max, 1/years) - 1; !math.IsInf(perYear, 0) {
		r.PerYear = &perYear
	}
	r.CDIPeriod = math.Pow(1+selic, years) - 1
	if r.CDIPeriod > 0 {
		r.CDIShare = r.Max / r.CDIPeriod
	}
	return r, true
}
