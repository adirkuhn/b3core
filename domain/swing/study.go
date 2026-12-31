package swing

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
)

const (
	// HistorySessions is how many sessions back the plans are played.
	HistorySessions = 500
	// windowBars is how many bars each session is read with: enough for the
	// average of 200 sessions, and the same for the past and for today.
	windowBars = 260
	// Bars is how many bars a study needs to play the whole history.
	Bars = HistorySessions + windowBars
	// minBars is the fewest bars that chart reads.
	minBars = 60
)

// Cause tells why a share has no idea.
type Cause string

// The causes.
const (
	// NoSetup: the chart says to wait.
	NoSetup Cause = "no_setup"
	// Losing: there is a plan, but those like it lost money on average.
	Losing Cause = "losing"
	// LittleReward: the next level is too close for the risk.
	LittleReward Cause = "little_reward"
	// FarStop: the last swing is too far.
	FarStop Cause = "far_stop"
	// ShortHistory: too few sessions to read.
	ShortHistory Cause = "short_history"
	// NotRead: the share did not trade in the session, or is not a share.
	NotRead Cause = "not_read"
)

// Missing explains a share without an idea.
type Missing struct {
	Cause Cause
	// Setup and Direction are those of the plan that was refused.
	Setup     Setup
	Direction chart.Direction
	// Average is what plans like a losing one made, in risks.
	Average *float64
	// Reason and Trigger are those of the decision to wait.
	Reason  chart.Reason
	Trigger *float64
}

// SignName is a sign that makes an idea stronger or weaker.
type SignName string

// The signs.
const (
	SignSMA20  SignName = "sma20"
	SignSMA200 SignName = "sma200"
	SignRSI    SignName = "rsi"
	SignVolume SignName = "volume"
	SignADX    SignName = "adx"
)

// Sign is a value of the last session against its limit.
type Sign struct {
	Name         SignName
	Agrees       bool
	Value, Limit float64
}

// Idea is a plan still waiting for its entry, with how plans like it did.
type Idea struct {
	Plan
	// ValidUntil is the last session the entry is good for.
	ValidUntil time.Time
	Odds       Odds
	Signs      []Sign
}

// Reading is what a session says about a share.
type Reading struct {
	Ticker  string
	Session time.Time
	Close   float64
	Ideas   []Idea
	// Missing is nil when there are ideas.
	Missing *Missing
}

// Filter narrows the ideas. Empty fields match everything.
type Filter struct {
	Direction chart.Direction
	Setup     Setup
}

// Best is the surest idea of a share that matches, or nil.
func (r Reading) Best(f Filter) *Idea {
	var best *Idea
	for i := range r.Ideas {
		idea := &r.Ideas[i]
		if f.Direction != "" && idea.Direction != f.Direction || f.Setup != "" && idea.Setup != f.Setup {
			continue
		}
		if best == nil || Compare(idea, best) < 0 {
			best = idea
		}
	}
	return best
}

// Share is what a list shows of a share.
type Share struct {
	Name string
	// Liquidity is the average traded value of the last sessions.
	Liquidity float64
	// Top tells one of the most traded stocks.
	Top bool
}

// Listed is a reading in a list.
type Listed struct {
	Reading
	Share
}

// Readings stores what the last scan said.
type Readings interface {
	// Replace keeps the readings of a session in place of the earlier ones. It
	// returns false, and changes nothing, when a later session is stored.
	Replace(ctx context.Context, session time.Time, readings []Reading) (bool, error)
	// List returns the readings of some shares and of the top most traded
	// stocks.
	List(ctx context.Context, tickers []string, top int) ([]Listed, error)
}

// Compare sorts the highest rate first, then the small samples, then none.
func Compare(a, b *Idea) int {
	rank := func(i *Idea) (int, float64, float64) {
		switch {
		case i == nil:
			return 2, 0, 0
		case i.Odds.Rate == nil:
			return 1, float64(i.Odds.Cases), 0
		}
		return 0, *i.Odds.Rate, *i.Odds.Average
	}
	groupA, rateA, averageA := rank(a)
	groupB, rateB, averageB := rank(b)
	return cmp.Or(cmp.Compare(groupA, groupB), cmp.Compare(rateB, rateA), cmp.Compare(averageB, averageA))
}

// attempt is a setup of a session with its plan, or the cause of none.
type attempt struct {
	plan  Plan
	cause Cause
}

// kind joins the plans of which one at a time is made.
type kind struct {
	setup     Setup
	direction chart.Direction
}

// Study is every plan of the history of a share.
type Study struct {
	bars []chart.Bar
	// attempts are those of each session.
	attempts [][]attempt
	last     chart.Analysis
}

// Read finds the setups and plans of the last HistorySessions sessions of
// prices adjusted for splits. Each session is read with what was known then.
func Read(bars []chart.Bar, t chart.Thresholds) Study {
	s := Study{bars: bars, attempts: make([][]attempt, len(bars))}
	if len(bars) < minBars {
		return s
	}
	pivots := chart.Pivots(bars, chart.PivotBars)
	setups := map[time.Time][]chart.Setup{}
	for _, found := range chart.EverySetup(bars) {
		setups[found.Date] = append(setups[found.Date], found)
	}
	for i := max(minBars-1, len(bars)-1-HistorySessions); i < len(bars); i++ {
		a, ok := chart.Classify(bars[max(0, i+1-windowBars):i+1], t)
		if !ok || a.Indicators.ATR == nil || *a.Indicators.ATR <= 0 {
			continue
		}
		try := func(setup Setup, d chart.Direction) {
			plan, cause := planAt(bars, pivots, i, *a.Indicators.ATR, setup, d)
			s.attempts[i] = append(s.attempts[i], attempt{plan, cause})
		}
		if a.Decision.Action == chart.Enter {
			try(setupOf(a.Regime), a.Decision.Direction)
		}
		for _, found := range setups[bars[i].Date] {
			try(Setup(found.Name), found.Direction)
		}
		s.last = a
	}
	return s
}

func setupOf(r chart.Regime) Setup {
	switch r {
	case chart.Uptrend, chart.Downtrend:
		return Trend
	case chart.BullishReversal, chart.BearishReversal:
		return Reversal
	}
	return RangeEdge
}

// Plans are those made after session i.
func (s Study) Plans(i int) []Plan {
	var out []Plan
	for _, a := range s.attempts[i] {
		if a.cause == "" {
			out = append(out, a.plan)
		}
	}
	return out
}

// Record plays every plan and counts those that closed. One at a time is
// played for each setup and direction, as a trader would.
func (s Study) Record() Record {
	record, busy := Record{}, map[kind]int{}
	for i := range s.bars {
		for _, p := range s.Plans(i) {
			k := kind{p.Setup, p.Direction}
			if until, ok := busy[k]; ok && i < until {
				continue
			}
			o := p.Play(s.bars, i)
			busy[k] = o.at
			if !o.closed() {
				continue
			}
			one := Tally{Cases: 1, Gain: o.Gain}
			if o.End == Won {
				one.Wins, one.Sessions = 1, o.Sessions
			}
			record[KeyOf(p)] = record[KeyOf(p)].plus(one)
		}
	}
	return record
}

// Draft is a reading that still lacks the odds, which need the record of
// every share. It keeps no prices, so that a scan can hold many.
type Draft struct {
	// Record is what the plans of the share did.
	Record  Record
	reading Reading
	// otherwise explains the share when no idea is left.
	otherwise Missing
}

// Draft finds the plans of the last session that still wait for their entry.
func (s Study) Draft() Draft {
	if len(s.bars) == 0 {
		return Draft{otherwise: Missing{Cause: NotRead}}
	}
	last := len(s.bars) - 1
	d := Draft{reading: Reading{Session: s.bars[last].Date, Close: s.bars[last].Close}}
	if len(s.bars) < minBars {
		d.otherwise = Missing{Cause: ShortHistory}
		return d
	}
	d.Record, d.otherwise = s.Record(), s.missing()
	seen := map[kind]bool{}
	// The newest plan of a setup replaces the earlier ones.
	for i := last; i >= 0 && i > last-EntrySessions; i-- {
		for _, p := range s.Plans(i) {
			k := kind{p.Setup, p.Direction}
			if seen[k] || p.Play(s.bars, i).End != Waiting {
				continue
			}
			seen[k] = true
			d.reading.Ideas = append(d.reading.Ideas, Idea{Plan: p, ValidUntil: calendar.SessionsAfter(p.Date, EntrySessions),
				Signs: s.signs(p.side())})
		}
	}
	return d
}

// Reading adds the odds from the record of all shares, and leaves out the
// plans that lost money on average.
func (d Draft) Reading(all Record) Reading {
	r := d.reading
	r.Ideas = nil
	missing := d.otherwise
	for _, idea := range d.reading.Ideas {
		k := KeyOf(idea.Plan)
		idea.Odds = all.Odds(k, d.Record[k])
		if !idea.Odds.Losing() {
			r.Ideas = append(r.Ideas, idea)
		} else if missing.Cause != Losing {
			missing = Missing{Cause: Losing, Setup: idea.Setup, Direction: idea.Direction, Average: idea.Odds.Average}
		}
	}
	slices.SortStableFunc(r.Ideas, func(a, b Idea) int { return Compare(&a, &b) })
	if len(r.Ideas) == 0 {
		r.Missing = &missing
	}
	return r
}

// missing prefers the plan that the chart left no room for to the decision to
// wait.
func (s Study) missing() Missing {
	for _, a := range s.attempts[len(s.bars)-1] {
		if a.cause != "" {
			return Missing{Cause: a.cause, Setup: a.plan.Setup, Direction: a.plan.Direction}
		}
	}
	d := s.last.Decision
	return Missing{Cause: NoSetup, Direction: d.Direction, Reason: d.Reason, Trigger: d.Trigger}
}

const (
	strongVolume = 1.5
	middleRSI    = 50
)

// signs read the last session for a side: 1 for a rise and -1 for a fall.
func (s Study) signs(side float64) []Sign {
	i, last := s.last.Indicators, s.bars[len(s.bars)-1].Close
	var out []Sign
	beyond := func(name SignName, average *float64) {
		if average != nil {
			out = append(out, Sign{name, (last-*average)*side > 0, last, *average})
		}
	}
	beyond(SignSMA20, i.SMA20)
	beyond(SignSMA200, i.SMA200)
	if i.RSI != nil {
		t := s.last.Thresholds
		agrees := *i.RSI > middleRSI && *i.RSI < t.Overbought
		if side < 0 {
			agrees = *i.RSI < middleRSI && *i.RSI > t.Oversold
		}
		out = append(out, Sign{SignRSI, agrees, *i.RSI, middleRSI})
	}
	if i.Volume != nil && i.VolumeAverage != nil && *i.VolumeAverage > 0 {
		ratio := *i.Volume / *i.VolumeAverage
		out = append(out, Sign{SignVolume, ratio >= strongVolume, ratio, strongVolume})
	}
	if i.ADX != nil && i.PlusDI != nil && i.MinusDI != nil {
		limit := s.last.Thresholds.TrendADX
		out = append(out, Sign{SignADX, *i.ADX >= limit && (*i.PlusDI-*i.MinusDI)*side > 0, *i.ADX, limit})
	}
	return out
}
