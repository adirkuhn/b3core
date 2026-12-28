package strategy

import (
	"math"
	"slices"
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
	// farthestDebit is the last expiry of a debit spread. The first comes from the rules.
	farthestDebit = 60
	minTrades     = 5
	// deltaTolerance is how far the delta of an option may be from the wanted one.
	deltaTolerance = 0.15
)

// Bracket tells whether options are cheap (Low), fair (Middle) or rich (High),
// from the IV Rank and the IV Percentile.
type Bracket string

// The brackets.
const (
	Low     Bracket = "low"
	Middle  Bracket = "middle"
	High    Bracket = "high"
	Unknown Bracket = "unknown"
)

// BracketOf returns Unknown without a rank. Both measures must agree, so that
// one spike in the window does not make options look cheap.
func BracketOf(rank *pricing.VolatilityRank, rules Rules) Bracket {
	switch {
	case rank == nil:
		return Unknown
	case rank.Value < rules.CheapRank && rank.Percentile < rules.CheapPercentile:
		return Low
	case rank.Value >= rules.RichRank && rank.Percentile >= rules.RichPercentile:
		return High
	default:
		return Middle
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
	// Date is the session.
	Date       time.Time
	Spot       float64
	Chart      chart.Analysis
	Rank       *pricing.VolatilityRank
	Volatility float64
	Calendar   calendar.Context
	// Selic is the yearly rate, such as 0.1365.
	Selic float64
	// Options are all options of the asset that were traded in the session.
	Options []market.OptionQuote
	Rules   Rules
	// Quality is the screener's rating of the company, nil when unknown.
	Quality *Quality
	// Release is the day the company is estimated to make its next results
	// public, nil when unknown.
	Release *time.Time
	// ResultsMove is the move the share usually makes on its results, as a
	// share of the price, nil when unknown.
	ResultsMove *float64
}

// Reason tells why a structure that fits the situation was left out.
type Reason string

// The reasons.
const (
	// NoExpiry means that no expiry has options traded enough to be priced.
	NoExpiry Reason = "no_expiry"
	// NotAtLevel means that a structure of two expiries needs the price at a level.
	NotAtLevel Reason = "not_at_level"
	// NoStrikes means that no expiry has the strikes, deltas or prices the structure needs.
	NoStrikes Reason = "no_strikes"
	// Implausible means that the prices gave no risk or no reward.
	Implausible Reason = "implausible"
	// TargetInValley means that a leveraged structure would lose at its target.
	TargetInValley Reason = "target_in_valley"
)

// Rejection is a structure left out, and why. Structure is empty when the
// whole situation was left out.
type Rejection struct {
	Structure Structure
	Reason    Reason
}

// maxExpiries is how many expiries of the window, from the closest to the
// typical one, a structure is tried on: weeklies and the next month's.
const maxExpiries = 6

// Suggest returns the positions that fit, if any.
func Suggest(s Situation) []Idea {
	ideas, _ := Consider(s)
	return ideas
}

// Consider returns the positions that fit, and the structures that fit the
// situation but were left out, with the reason of the expiry closest to the
// typical one. A structure is built on every expiry of its window and the one
// with the best score is kept.
func Consider(s Situation) ([]Idea, []Rejection) {
	menusOf := menusOf(s)
	usual := menusOf(Collar)
	if len(usual) == 0 && len(menusOf(BullCallSpread)) == 0 && len(menusOf(ShortPut)) == 0 {
		return nil, []Rejection{{Reason: NoExpiry}}
	}
	sessions := 0
	if len(usual) > 0 {
		sessions = usual[0].sessions
	}
	walls := wallsOf(s)
	trigger := located(s, walls, setupsOf(s))
	var ideas []Idea
	var rejected []Rejection
	for _, structure := range append(structuresFor(s, sessions, trigger, walls), customsFor(s, trigger)...) {
		menus := menusOf(structure)
		if (lineStructures(structure) || chatLines(structure)) && !slices.ContainsFunc(menus, func(m menu) bool { return m.long != nil }) {
			rejected = append(rejected, Rejection{structure, NoExpiry})
			continue
		}
		if twoExpiries(structure) && !atLevel(s, walls, callSide(structure)) {
			rejected = append(rejected, Rejection{structure, NotAtLevel})
			continue
		}
		// Every expiry of the window is tried, the next month's too, and the
		// best score per year wins; the expiry closest to the typical one wins
		// unless another beats it by expiryMargin.
		reason := NoExpiry
		var best Idea
		bestScore, found := 0.0, false
		for _, m := range menus {
			idea, why, ok := ideaOf(s, m, structure, trigger)
			if !ok {
				if !found {
					reason = why
				}
				// A target in the valley tells the move, not the expiry, is too small.
				if why == TargetInValley {
					break
				}
				continue
			}
			// Expiries compare by the score per year; another one must beat the
			// typical one clearly.
			if score := m.score(idea.Legs) / m.years(); !found || score > bestScore+expiryMargin {
				best, bestScore, found = idea, score, true
			}
		}
		if found {
			ideas = append(ideas, best)
		} else {
			rejected = append(rejected, Rejection{structure, reason})
		}
	}
	return ideas, rejected
}

// expiriesOf are the windows of the expiries a strategy is built on: its own,
// the later one of the calendars and the long one of the THLs.
type expiriesOf struct{ own, later, long window }

// menusOf returns the menus of each strategy, by the windows its parameters
// give, read once per set of windows. A debit spread not tuned takes its
// first expiry from the settings.
func menusOf(s Situation) func(Structure) []menu {
	read := map[expiriesOf][]menu{}
	return func(structure Structure) []menu {
		if c, ok := s.Rules.custom(structure); ok {
			w := expiriesOf{own: windowFrom(c.Template.Expiry), later: laterWindow, long: longWindow}
			if c.Template.laterLegs() {
				w.later = windowFrom(c.Template.LaterExpiry)
			}
			return readMenus(s, read, w, true)
		}
		tune := s.Rules.tuning(structure)
		w := expiriesOf{own: tune.window("")}
		if longer(structure) {
			if _, ok := tune.set("nearest_sessions"); !ok {
				w.own.nearest = float64(s.Rules.DebitMinSessions)
			}
			if _, ok := tune.set("typical_sessions"); !ok {
				w.own.typical = float64(s.Rules.DebitMinSessions)
			}
		}
		usual := !longer(structure) && !premium(structure)
		if usual {
			w.later, w.long = laterWindow, longWindow
			if twoExpiries(structure) {
				w.later = tune.window("later_")
			}
			if lineStructures(structure) || chatLines(structure) {
				w.long = tune.window("long_")
			}
		}
		return readMenus(s, read, w, usual)
	}
}

// readMenus returns the menus of a set of windows, read once.
func readMenus(s Situation, read map[expiriesOf][]menu, w expiriesOf, others bool) []menu {
	key := w
	if !others {
		key.later, key.long = window{}, window{}
	}
	if menus, ok := read[key]; ok {
		return menus
	}
	menus := newMenus(s, int(w.own.nearest), int(w.own.typical), int(w.own.farthest))
	if others {
		for i := range menus {
			menus[i] = menus[i].withLater(s, w.later).withLong(s, w.long)
		}
	}
	read[key] = menus
	return menus
}

func windowFrom(w Window) window {
	return window{float64(w.Nearest), float64(w.Typical), float64(w.Farthest)}
}

// customsFor are the strategies admins built that the situation calls for.
func customsFor(s Situation, trigger *chart.Setup) []Structure {
	var out []Structure
	for _, c := range s.Rules.Customs {
		if c.Enabled && c.Template.fits(s, trigger) {
			out = append(out, c.Key)
		}
	}
	return out
}

// ideaOf builds a structure on the expiry of a menu.
func ideaOf(s Situation, m menu, structure Structure, trigger *chart.Setup) (Idea, Reason, bool) {
	if why, against := againstResults(structure, s, m.expiry); against {
		return Idea{}, why, false
	}
	if why, against := againstMoves(structure, s, m); against {
		return Idea{}, why, false
	}
	custom, isCustom := s.Rules.custom(structure)
	if isCustom && custom.Template.BeforeResults && (s.Release == nil || !m.expiry.After(*s.Release)) {
		return Idea{}, ExpiryBeforeResults, false
	}
	legs, ok := m.build(structure, s)
	if !ok {
		return Idea{}, NoStrikes, false
	}
	// A box loses nothing anywhere: its risk is the rate it lends at. A call
	// sold alone loses without a limit, but it must earn something, and so
	// must a strategy built by an admin whose loss has no limit.
	_, limitedLoss := legs.MaxLoss()
	unlimited := SellsAlone(structure) || isCustom && !limitedLoss
	switch {
	case structure == Box:
	case unlimited:
		if profit, _ := legs.MaxProfit(); profit <= 0 {
			return Idea{}, Implausible, false
		}
	case !plausible(legs):
		return Idea{}, Implausible, false
	}
	idea := Idea{
		Structure: structure, Expiry: m.expiry, Legs: legs, Levels: levelsOf(structure, legs, s),
		ProbChart: s.Chart.Score,
		ProbTheoretical: legs.ProbabilityOfProfit(pricing.Distribution{Spot: s.Spot, Volatility: s.Volatility,
			Years: float64(m.sessions) / pricing.SessionsPerYear, Rate: pricing.ContinuousRate(s.Selic)}),
		Plan: new(planOf(structure, legs, m.expiry, s.Rules)),
	}
	if s.Rules.MarginShock > 0 {
		idea.Plan.Margin = new(math.Round(legs.StressLoss(s.Spot, s.Rules.MarginShock)*100) / 100)
	}
	if typical, priced, ok := movesOf(structure, s, m); ok {
		idea.Plan.TypicalMove, idea.Plan.PricedMove = &typical, &priced
	}
	if structure == Box {
		rate, _ := boxRate(legs, m.years(), s.Rules.Fees.For(Box))
		idea.Plan.AnnualRate = new(rate)
	}
	if trigger != nil && slices.Contains(triggerStructures(*trigger, BracketOf(s.Rank, s.Rules)), structure) {
		idea.Plan.Trigger = trigger.Name
	}
	if leveraged(structure) {
		// It pays only past its valley: one whose target is in the valley
		// would lose where it means to win.
		target := idea.Levels.TargetUpper
		if structure == LeveragedFence || structure == PutBackspread {
			target = idea.Levels.TargetLower
		}
		if target == nil || legs.ProfitAt(*target) <= 0 {
			return Idea{}, TargetInValley, false
		}
		if _, limited := legs.MaxProfit(); !limited {
			idea.Plan.ProfitAtTarget = new(legs.ProfitAt(*target))
		}
	}
	if premium(structure) {
		premiumPlan(idea.Plan, legs, m.expiry, s.Rules.tuning(structure))
	}
	if lineStructures(structure) {
		// A THL is rolled each month while the price stays in the band.
		low, high := m.band()
		idea.Levels.TargetLower, idea.Levels.TargetUpper = &low, &high
		if b := legs.Breakevens(); len(b) == 2 {
			idea.Levels.StopLower, idea.Levels.StopUpper = &b[0], &b[1]
		}
		idea.Plan.Roll = true
	}
	returns, ok := ReturnsOf(legs, m.sessions, s.Selic, s.Rules.Fees.For(structure))
	if unlimited && idea.Plan.Margin != nil {
		returns, ok = ReturnsOnMargin(legs, m.sessions, s.Selic, s.Rules.Fees.For(structure), *idea.Plan.Margin)
	}
	if ok {
		idea.Returns = &returns
	}
	return idea, "", true
}

// longer tells the structures that buy options and need time: they take an
// expiry at least DebitMinSessions away.
func longer(structure Structure) bool {
	return structure == BullCallSpread || structure == BearPutSpread || structure == CallBackspread ||
		structure == PutBackspread || structure == BrokenWingPut
}

// leveraged tells the structures that pay only past a valley, on a strong
// move: they are left out when their target is short of it.
func leveraged(structure Structure) bool {
	return structure == CallBackspread || structure == PutBackspread || structure == MonsterSlide || structure == LeveragedFence
}

// setupsOf returns the setups that completed in the session.
func setupsOf(s Situation) []chart.Setup {
	var out []chart.Setup
	for _, setup := range s.Chart.Setups {
		if setup.Date.Equal(s.Date) {
			out = append(out, setup)
		}
	}
	return out
}

// located keeps the first setup that is where it means something: within an
// ATR of its level. A setup that turns looks below the price when bullish,
// at the support or the put wall, and above it when bearish, at the
// resistance or the call wall. A breakout looks at the level it is to break:
// above the price when bullish, below it when bearish.
func located(s Situation, walls *market.Gamma, setups []chart.Setup) *chart.Setup {
	for i, setup := range setups {
		if atLevel(s, walls, (setup.Direction == chart.Bearish) != setup.Breakout()) {
			return &setups[i]
		}
	}
	return nil
}

// wallsOf reads the walls of the open options, nil without open interest.
func wallsOf(s Situation) *market.Gamma {
	if g, ok := market.GammaOf(s.Spot, s.Date, s.Selic, s.Options); ok {
		return &g
	}
	return nil
}

// atLevel tells whether the price is within an ATR of a floor, the support
// or the put wall, or with ceiling of the resistance or the call wall.
func atLevel(s Situation, walls *market.Gamma, ceiling bool) bool {
	if s.Chart.Indicators.ATR == nil {
		return false
	}
	levels := []float64{s.Chart.Support}
	if ceiling {
		levels = []float64{s.Chart.Resistance}
	}
	if walls != nil {
		if ceiling {
			levels = append(levels, walls.CallWall)
		} else {
			levels = append(levels, walls.PutWall)
		}
	}
	for _, level := range levels {
		if math.Abs(s.Spot-level) <= *s.Chart.Indicators.ATR {
			return true
		}
	}
	return false
}

// triggered is the debit spread that a setup calls for.
func triggered(d chart.Direction) Structure {
	if d == chart.Bearish {
		return BearPutSpread
	}
	return BullCallSpread
}

func structuresFor(s Situation, sessionsToExpiry int, trigger *chart.Setup, walls *market.Gamma) []Structure {
	out := regimeStructures(s, sessionsToExpiry)
	bracket := BracketOf(s.Rank, s.Rules)
	var first []Structure
	add := func(structures ...Structure) {
		for _, structure := range structures {
			if !slices.Contains(out, structure) && !slices.Contains(first, structure) {
				first = append(first, structure)
			}
		}
	}
	if trigger != nil {
		add(triggerStructures(*trigger, bracket)...)
	}
	// A range turns at its levels: at the support it sells a bullish spread,
	// at the resistance a bearish one. Buying a spread needs a setup.
	if s.Chart.Regime == chart.Range && (bracket == Middle || bracket == High) {
		if atLevel(s, walls, false) {
			add(BullPutSpread)
		}
		if atLevel(s, walls, true) {
			add(BearCallSpread)
		}
	}
	add(volatilityStructures(s, bracket)...)
	out = append(append(first, out...), lineStructuresFor(s, bracket, walls)...)
	out = append(out, premiumStructures(s, bracket)...)
	return slices.DeleteFunc(out, func(structure Structure) bool { return !s.Rules.On(structure) })
}

// lineStructuresFor are the THLs, which want a fair or rich volatility: the
// plain and the mesh in a range, financed ones in an uptrend or at a support.
func lineStructuresFor(s Situation, bracket Bracket, walls *market.Gamma) []Structure {
	if bracket != Middle && bracket != High {
		return nil
	}
	switch s.Chart.Regime {
	case chart.Uptrend, chart.BullishReversal:
		return []Structure{THLStraddle, THLStrangle}
	case chart.Range:
		if atLevel(s, walls, false) {
			return []Structure{THL, THLMesh, THLStraddle, THLStrangle}
		}
		return []Structure{THL, THLMesh}
	}
	return nil
}

// triggerStructures are the structures a setup calls for. A false breakout
// also calls, at any volatility, for the leveraged structure of its turn: tops
// come from false breakouts, so the test of the top sets up a fence.
func triggerStructures(setup chart.Setup, bracket Bracket) []Structure {
	out := setupStructures(setup.Direction, bracket)
	if setup.Name == chart.FalseBreakout {
		turn := Sigo
		if setup.Direction == chart.Bearish {
			turn = LeveragedFence
		}
		out = append(out, turn)
	}
	return out
}

// setupStructures are the spreads a setup adds in its direction, whatever the
// regime: bought while options are cheap, sold while they are rich, both at a
// fair volatility.
func setupStructures(d chart.Direction, bracket Bracket) []Structure {
	credit := BullPutSpread
	if d == chart.Bearish {
		credit = BearCallSpread
	}
	switch bracket {
	case Low:
		return []Structure{triggered(d)}
	case Middle:
		return []Structure{triggered(d), credit}
	case High:
		return []Structure{credit}
	}
	return nil
}

// regimeStructures buys options alone only while they are cheap and sells
// them alone only while they are rich. At a fair volatility it takes the
// structures that buy and sell about as much volatility: vertical spreads,
// the covered call, the butterfly and the calendar. Without a known
// volatility it keeps to the collar and the rate trade.
func regimeStructures(s Situation, sessionsToExpiry int) []Structure {
	bracket := BracketOf(s.Rank, s.Rules)
	switch s.Chart.Regime {
	case chart.Uptrend, chart.BullishReversal:
		switch bracket {
		case Low:
			return []Structure{BullCallSpread, CallBackspread, MonsterSlide, PMCC, RateTrade, Box}
		case High:
			return []Structure{BullPutSpread, CoveredCall, Sigo, Slide, CoveredStrangle, BoosterVertical, BoosterReverse,
				DiagonalBooster, ReverseDiagonalBooster, TimeSlide, SlideLeao, LeveragedSeagull, LockedSeagull, RateTrade, Box}
		case Middle:
			return []Structure{BullCallSpread, BullPutSpread, CoveredCall, Collar, PMCC, RateTrade, Box}
		default:
			return []Structure{Collar, RateTrade, Box}
		}
	case chart.Downtrend, chart.BearishReversal:
		switch bracket {
		case Low:
			return []Structure{BearPutSpread, PutBackspread, BrokenWingPut, LeveragedFence, PMCP, Collar}
		case High:
			return []Structure{BearCallSpread, Collar, Fence, StrangleLongPut}
		case Middle:
			return []Structure{BearPutSpread, BearCallSpread, Collar, Fence, PMCP, StrangleLongPut}
		default:
			return []Structure{Collar}
		}
	default:
		switch {
		case bracket == High:
			return []Structure{IronCondor, CoveredCall, EquityButterfly, CoveredStraddle, Hexabox, HorizontalCallBooster,
				HorizontalPutBooster, ITMGut, CoveredGut, TLAD, Atlas, StrangleLongPut, RateTrade, Box}
		case bracket == Low && s.Calendar.CopomKnown && s.Calendar.SessionsToCopom < sessionsToExpiry:
			return []Structure{LongStraddle, RateTrade, Box}
		case bracket == Low:
			// A calendar buys the later, cheap volatility; a butterfly costs little.
			return []Structure{EquityButterfly, TimeSlide, RateTrade, Box}
		case bracket == Middle:
			return []Structure{EquityButterfly, IronCondor, TimeSlide, CoveredCall, CoveredGut, StrangleLongPut, RateTrade, Box}
		default:
			return []Structure{RateTrade, Box}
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
	// rate is the risk-free rate, continuously compounded.
	riskFree float64
	// volatility is that of the share, which scores positions.
	volatility float64
	// later is the menu of a later expiry, for structures with two.
	later *menu
	// long is the menu of an expiry four to six months away, for the THLs.
	long *menu
	fees Fees
	// tune holds the parameters of the strategy being built.
	tune tuning
}

// newMenus returns the menus of up to maxExpiries expiries from nearest to
// farthest sessions away, the closest to typical first.
func newMenus(s Situation, nearest, typical, farthest int) []menu {
	var out []menu
	rest := s
	for range maxExpiries {
		m, ok := newMenu(rest, nearest, typical, farthest)
		if !ok {
			break
		}
		out = append(out, m)
		rest.Options = slices.DeleteFunc(slices.Clone(rest.Options), func(o market.OptionQuote) bool { return o.Expiry.Equal(m.expiry) })
	}
	return out
}

// newMenu takes the expiry from nearest to farthest sessions away that is
// closest to typical.
func newMenu(s Situation, nearest, typical, farthest int) (menu, bool) {
	m := menu{spot: s.Spot, riskFree: pricing.ContinuousRate(s.Selic), volatility: s.Volatility, fees: s.Rules.Fees}
	distance := math.MaxInt
	for _, o := range s.Options {
		if o.Valuation == nil || o.Trades < minTrades {
			continue
		}
		n := calendar.SessionsBetween(o.Date, o.Expiry)
		if n < nearest || n > farthest {
			continue
		}
		d := max(n-typical, typical-n)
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

func (m menu) build(structure Structure, s Situation) (Position, bool) {
	rules := s.Rules
	if c, ok := rules.custom(structure); ok {
		return m.fromTemplate(c.Template)
	}
	m.tune = rules.tuning(structure)
	// The other expiries are shared by the strategies: each gets its copy.
	if m.later != nil {
		later := *m.later
		later.tune, m.later = m.tune, &later
	}
	if m.long != nil {
		long := *m.long
		long.tune, m.long = m.tune, &long
	}
	highest := math.Inf(1)
	switch structure {
	case BullCallSpread:
		return m.debit(pricing.Call, rules.MaxDebitShare)
	case BearPutSpread:
		return m.debit(pricing.Put, rules.MaxDebitShare)
	case RateTrade:
		return m.rate(rules.RateMinYield)
	case BullPutSpread:
		return m.credit(pricing.Put, m.tune.of("lowest_delta"), m.tune.of("highest_delta"))
	case BearCallSpread:
		return m.credit(pricing.Call, m.tune.of("lowest_delta"), m.tune.of("highest_delta"))
	case IronCondor:
		puts, ok1 := m.credit(pricing.Put, m.tune.of("lowest_delta"), m.tune.of("highest_delta"))
		calls, ok2 := m.credit(pricing.Call, m.tune.of("lowest_delta"), m.tune.of("highest_delta"))
		return append(puts, calls...), ok1 && ok2
	case CoveredCall:
		call, ok := m.find(Sell, pricing.Call, m.tune.of("sold_delta"), m.spot, highest)
		return Position{m.stock, call}, ok
	case Collar:
		put, ok1 := m.find(Buy, pricing.Put, m.tune.of("put_delta"), 0, m.spot)
		call, ok2 := m.find(Sell, pricing.Call, m.tune.of("call_delta"), m.spot, highest)
		return Position{m.stock, put, call}, ok1 && ok2
	case CallBackspread:
		return m.backspread()
	case Sigo:
		return m.sigo()
	case BrokenWingPut:
		return m.brokenWing(rules.MaxDebitShare)
	case EquityButterfly:
		return m.equityButterfly()
	case CoveredStrangle:
		return m.coveredStrangle()
	case CoveredStraddle:
		return m.coveredStraddle()
	case Slide:
		return m.slide(s.Chart.Support)
	case MonsterSlide:
		return m.monster()
	case LeveragedFence:
		return m.fence()
	case PutBackspread:
		return m.putBackspread()
	case ShortPut:
		return m.shortPut()
	case ProtectedShortCall:
		return m.protectedShortCall()
	case THL:
		return m.atTheMoney()
	case THLMesh:
		return m.mesh()
	case THLStraddle:
		return m.financedStraddle()
	case THLStrangle:
		return m.financedStrangle()
	case Fence:
		return m.classicFence()
	case Hexabox:
		return m.hexabox(s.Chart.Support, s.Chart.Resistance)
	case BoosterVertical:
		return m.boosterVertical(rules.MaxDebitShare)
	case BoosterReverse:
		return m.boosterReverse()
	case DiagonalBooster:
		return m.diagonalBooster(rules.MaxDebitShare)
	case HorizontalCallBooster:
		return m.horizontalBooster(pricing.Call)
	case HorizontalPutBooster:
		return m.horizontalBooster(pricing.Put)
	case ReverseDiagonalBooster:
		return m.reverseDiagonal()
	case TimeSlide:
		return m.timeSlide(s.Chart.Support, rules.MaxDebitShare)
	case SlideLeao:
		return m.slideLeao(s.Chart.Support)
	case ITMGut:
		return m.itmGut()
	case CoveredGut:
		return m.coveredGut()
	case LeveragedSeagull:
		return m.seagull(false)
	case LockedSeagull:
		return m.seagull(true)
	case TLAD:
		return m.tlad(false)
	case Atlas:
		return m.tlad(true)
	case StrangleLongPut:
		return m.strangleLongPut()
	case PMCC:
		return m.poorMans(pricing.Call)
	case PMCP:
		return m.poorMans(pricing.Put)
	case Box:
		return m.box()
	case ShortStrangle:
		return m.shortStrangle()
	case ShortStraddle:
		return m.shortStraddle()
	case LongStrangle:
		return m.longStrangle(s)
	case LongStraddle:
		call, ok1 := m.find(Buy, pricing.Call, 0.50, 0, highest)
		put, ok2 := m.find(Buy, pricing.Put, 0.50, math.Nextafter(call.Strike, 0), math.Nextafter(call.Strike, highest))
		return Position{call, put}, ok1 && ok2
	}
	return nil, false
}

// Deltas of the call backspread: the call sold is near the money, the two
// bought are as far out as a usual credit spread sells.
const (
	backspreadSold   = 0.55
	backspreadBought = 0.27
)

// backspread sells a call near the money and buys two above it. Its cost is
// whatever the chain gives, a credit or a debit, and is shown as such.
func (m menu) backspread() (Position, bool) {
	sold, ok := m.find(Sell, pricing.Call, m.tune.of("sold_delta"), 0, math.Inf(1))
	if !ok {
		return nil, false
	}
	bought, ok := m.find(Buy, pricing.Call, m.tune.of("bought_delta"), sold.Strike, math.Inf(1))
	bought.Quantity = 2
	// A higher call that costs as much tells last trades at different times.
	return Position{sold, bought}, ok && bought.Price < sold.Price
}

// debit buys an option and sells one further from the money, for at most the
// share of the distance between their strikes. Of the spreads that qualify it
// takes the best score, then the one bought nearest to the money, which
// follows the share soonest, and then the narrowest.
func (m menu) debit(kind pricing.Kind, share float64) (Position, bool) {
	var best Position
	bestScore := 0.0
	for _, b := range m.options {
		if b.Kind != kind || math.Abs(b.Valuation.Delta) < m.tune.of("least_delta") {
			continue
		}
		for _, o := range m.options {
			further := o.Strike > b.Strike
			if kind == pricing.Put {
				further = o.Strike < b.Strike
			}
			if o.Kind != kind || !further {
				continue
			}
			p := Position{leg(Buy, b), leg(Sell, o)}
			if cost := p.Cost(); cost <= 0 || cost > share*width(p) || !m.coherent(b, o, cost) {
				continue
			}
			if score := m.score(p); best == nil || better(score, bestScore, p, best, m.spot) {
				best, bestScore = p, score
			}
		}
	}
	return best, best != nil
}

// A vertical's price may differ from that of the model, with both options at
// their mean volatility, by verticalTolerance of it and a cent: a skew moves
// it that much, but more is the close of another hour.
const verticalTolerance = 0.25

// coherent tells whether the net price of a vertical, received for a credit
// spread and paid for a debit one, is near that of the model. The enumeration
// looks for the best price, so it would otherwise take stale closes.
func (m menu) coherent(near, far market.OptionQuote, price float64) bool {
	volatility := (near.Valuation.Volatility + far.Valuation.Volatility) / 2
	value := func(o market.OptionQuote) float64 {
		return pricing.Option{Kind: o.Kind, Spot: m.spot, Strike: o.Strike, Years: m.years(), Rate: m.riskFree}.Price(volatility)
	}
	model := value(near) - value(far)
	return math.Abs(price-model) <= verticalTolerance*model+0.01
}

// minDebitDelta keeps out options so far from the money that they hardly move.
const minDebitDelta = 0.15

// coveredDelta is the delta of the call sold on a share held, and of the legs
// of a collar.
const coveredDelta = 0.30

func nearer(p, than Position, spot float64) bool {
	a, b := math.Abs(p[0].Strike-spot), math.Abs(than[0].Strike-spot)
	if a != b {
		return a < b
	}
	return width(p) < width(than)
}

// rate buys the share and sells the call in the money that protects the most
// among those that earn at least the yield to the expiry.
func (m menu) rate(minYield float64) (Position, bool) {
	var best Position
	for _, o := range m.options {
		if o.Kind != pricing.Call || o.Strike >= m.spot || o.Close >= m.spot {
			continue
		}
		if (o.Strike+o.Close-m.spot)/(m.spot-o.Close) < minYield {
			continue
		}
		if best == nil || o.Close > best[1].Price {
			best = Position{m.stock, leg(Sell, o)}
		}
	}
	return best, best != nil
}

// credit sells an option whose delta is between the bounds and buys one
// further from the money. Of every such pair it takes the best score.
func (m menu) credit(kind pricing.Kind, lowest, highest float64) (Position, bool) {
	var best Position
	bestScore := 0.0
	for _, s := range m.options {
		if delta := math.Abs(s.Valuation.Delta); s.Kind != kind || delta < lowest || delta > highest {
			continue
		}
		for _, b := range m.options {
			further := b.Strike > s.Strike
			if kind == pricing.Put {
				further = b.Strike < s.Strike
			}
			if b.Kind != kind || !further || math.Abs(b.Valuation.Delta) < minWingDelta {
				continue
			}
			p := Position{leg(Sell, s), leg(Buy, b)}
			if !plausible(p) || !m.coherent(s, b, -p.Cost()) {
				continue
			}
			if score := m.score(p); best == nil || better(score, bestScore, p, best, m.spot) {
				best, bestScore = p, score
			}
		}
	}
	return best, best != nil
}

// Delta bands of the credit spreads: the option sold is out of the money, the
// one bought still moves with the share.
const (
	creditLowest  = 0.15
	creditHighest = 0.45
	condorLowest  = 0.10
	condorHighest = 0.30
	minWingDelta  = 0.05
)

// expiryMargin is how much more score per year another expiry needs to
// replace the one closest to the typical: five percent of the most it can
// lose. scoreTolerance is the difference of score that the prices, rounded
// to the cent, can make by themselves within an expiry.
const (
	expiryMargin   = 0.05
	scoreTolerance = 0.01
)

func (m menu) years() float64 { return float64(m.sessions) / pricing.SessionsPerYear }

// score is the expected profit at expiry over the most the position can
// lose, under the log-normal distribution of the share at its own
// volatility. Options priced above that volatility score as sold, below it
// as bought.
func (m menu) score(p Position) float64 {
	loss, limited := p.MaxLoss()
	if !limited || loss <= 0 {
		return math.Inf(-1)
	}
	d := pricing.Distribution{Spot: m.spot, Years: m.years(), Rate: m.riskFree,
		Volatility: m.volatility}
	return d.Expected(p.ProfitAt) / loss
}

// better orders candidates by score, then by the strike nearest the money,
// then by the narrowest, so that the choice does not depend on the order of
// the chain.
func better(score, than float64, p, other Position, spot float64) bool {
	if math.Abs(score-than) > scoreTolerance {
		return score > than
	}
	return nearer(p, other, spot)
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
	case BullCallSpread, BullPutSpread, CoveredCall, CallBackspread, Sigo, Slide, CoveredStrangle, BoosterVertical,
		BoosterReverse, MonsterSlide, DiagonalBooster, ReverseDiagonalBooster, TimeSlide, SlideLeao, LeveragedSeagull,
		LockedSeagull, PMCC:
		if d := s.Spot - s.Chart.Support; d > 0 {
			risk = math.Min(risk, math.Max(d, noise))
		}
		l.StopLower, l.TargetUpper = new(s.Spot-risk), new(s.Spot+2*risk)
	case BearPutSpread, BearCallSpread, BrokenWingPut, LeveragedFence, PutBackspread, PMCP, StrangleLongPut:
		if d := s.Chart.Resistance - s.Spot; d > 0 {
			risk = math.Min(risk, math.Max(d, noise))
		}
		l.StopUpper, l.TargetLower = new(s.Spot+risk), new(math.Max(s.Spot-2*risk, 0))
	case Collar:
		l.StopLower, l.TargetUpper = new(legs[1].Strike), new(legs[2].Strike)
	case Fence:
		// The protection ends at the put sold; the gain at the call.
		l.StopLower, l.TargetUpper = new(legs[2].Strike), new(legs[3].Strike)
	case RateTrade:
		l.StopLower, l.TargetUpper = new(legs[0].Price-legs[1].Price), new(legs[1].Strike)
	case IronCondor:
		l.TargetLower, l.TargetUpper = new(legs[0].Strike), new(legs[2].Strike)
		if b := legs.Breakevens(); len(b) == 2 {
			l.StopLower, l.StopUpper = &b[0], &b[1]
		}
	case LongStraddle, LongStrangle:
		if b := legs.Breakevens(); len(b) == 2 {
			l.TargetLower, l.TargetUpper = &b[0], &b[1]
		}
	case ShortStrangle, ShortStraddle:
		// It earns most between the strikes sold and loses past the break-evens.
		l.TargetLower, l.TargetUpper = new(math.Min(legs[0].Strike, legs[1].Strike)), new(math.Max(legs[0].Strike, legs[1].Strike))
		if b := legs.Breakevens(); len(b) == 2 {
			l.StopLower, l.StopUpper = &b[0], &b[1]
		}
	case EquityButterfly, CoveredStraddle, Hexabox, HorizontalCallBooster, HorizontalPutBooster, ITMGut, CoveredGut, TLAD, Atlas:
		// Sideways structures lose outside their break-evens.
		if b := legs.Breakevens(); len(b) > 0 {
			l.StopLower = &b[0]
			if len(b) > 1 {
				l.StopUpper = &b[len(b)-1]
			}
		}
	}
	return l
}
