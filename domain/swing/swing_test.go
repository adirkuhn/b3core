package swing_test

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/swing"
)

// bar has the open, high, low and close of a session.
type bar [4]float64

func sessions(prices ...bar) []chart.Bar {
	date := calendar.Date(2024, time.January, 2)
	out := make([]chart.Bar, len(prices))
	for i, p := range prices {
		out[i] = chart.Bar{Date: date, Open: p[0], High: p[1], Low: p[2], Close: p[3], Volume: 1e6}
		date = calendar.NextSession(date)
	}
	return out
}

// walk is a random history that trends and turns.
func walk(seed uint64, n int) []chart.Bar {
	r := rand.New(rand.NewPCG(seed, 7))
	price, out := 30.0, make([]bar, n)
	for i := range out {
		open := price * (1 + r.NormFloat64()*0.004)
		price = open * math.Exp(0.004*math.Sin(float64(i)/25)+r.NormFloat64()*0.014)
		high, low := max(open, price)*(1+r.Float64()*0.008), min(open, price)*(1-r.Float64()*0.008)
		out[i] = bar{open, high, low, price}
	}
	return sessions(out...)
}

var buy = swing.Plan{Setup: swing.Trend, Direction: chart.Bullish, Entry: 10, Stop: 9, Target: 12}
var sell = swing.Plan{Setup: swing.Trend, Direction: chart.Bearish, Entry: 10, Stop: 11, Target: 8}

func TestAPlanPlaysOutOverTheNextSessions(t *testing.T) {
	quiet, setup := bar{9.8, 9.9, 9.7, 9.8}, bar{9.5, 9.9, 9.4, 9.8}
	held := bar{10.2, 10.5, 10, 10.2}
	repeat := func(b bar, n int) (out []bar) {
		for range n {
			out = append(out, b)
		}
		return out
	}
	const cost = 10 * swing.Cost
	for name, tt := range map[string]struct {
		plan swing.Plan
		next []bar
		end  swing.End
		// gain is in risks, after the costs.
		gain float64
	}{
		"nothing yet":                      {buy, []bar{quiet, quiet}, swing.Waiting, 0},
		"the entry expires":                {buy, []bar{quiet, quiet, quiet, {10, 13, 10, 13}}, swing.Expired, 0},
		"the stop comes before the entry":  {buy, []bar{{9.5, 9.6, 8.9, 9}, {10, 13, 10, 13}}, swing.Expired, 0},
		"it opens beyond the target":       {buy, []bar{{12.5, 13, 12, 13}}, swing.Expired, 0},
		"open":                             {buy, []bar{{9.8, 10.5, 9.8, 10.4}}, swing.Open, 0},
		"target":                           {buy, []bar{{9.8, 10.5, 9.8, 10.4}, {10.5, 12.1, 10.4, 12}}, swing.Won, 2 - cost},
		"stop":                             {buy, []bar{{9.8, 10.5, 9.8, 10.4}, {10, 10, 8.9, 9}}, swing.Stopped, -1 - cost},
		"both in a session count the stop": {buy, []bar{{9.8, 10.5, 9.8, 10.4}, {10, 12.5, 8.9, 9}}, swing.Stopped, -1 - cost},
		"entry and stop in a session":      {buy, []bar{{9.8, 10.5, 8.9, 9}}, swing.Stopped, -1 - cost},
		"a gap through the stop":           {buy, []bar{{9.8, 10.5, 9.8, 10.4}, {8.5, 8.6, 8.4, 8.5}}, swing.Stopped, -1.5 - cost},
		"it enters at the open of a gap":   {buy, []bar{{10.5, 10.6, 10.2, 10.4}, {10.5, 12.1, 10.4, 12}}, swing.Won, 1.5 - 10.5*swing.Cost},
		"out of time":                      {buy, append([]bar{{9.8, 10.5, 9.8, 10.4}}, repeat(held, 20)...), swing.TimedOut, 0.2 - cost},
		"a sale that wins":                 {sell, []bar{{10.2, 10.3, 9.9, 9.9}, {9, 9, 7.9, 8}}, swing.Won, 2 - cost},
		"a sale that is stopped":           {sell, []bar{{10.2, 10.3, 9.9, 9.9}, {10, 11.2, 9.8, 11}}, swing.Stopped, -1 - cost},
	} {
		t.Run(name, func(t *testing.T) {
			got := tt.plan.Play(sessions(append([]bar{setup}, tt.next...)...), 0)
			if got.End != tt.end || math.Abs(got.Gain-tt.gain) > 1e-9 {
				t.Errorf("got %+v, want %s and %v", got, tt.end, tt.gain)
			}
		})
	}
}

// Every plan must be the one a reader would have had on that day: the later
// sessions change neither the plans nor how the closed ones ended.
func TestTheLaterSessionsDoNotChangeThePlansOfTheEarlierOnes(t *testing.T) {
	plans := 0
	for seed := range uint64(6) {
		bars := walk(seed, 420)
		all := swing.Read(bars, chart.DefaultThresholds)
		for _, n := range []int{300, 333, 390} {
			before := swing.Read(bars[:n], chart.DefaultThresholds)
			for i := 60; i < n; i++ {
				if !reflect.DeepEqual(all.Plans(i), before.Plans(i)) {
					t.Fatalf("seed %d: session %d of %d reads %+v, and later %+v", seed, i, n, before.Plans(i), all.Plans(i))
				}
				plans += len(before.Plans(i))
			}
		}
	}
	if plans < 200 {
		t.Errorf("only %d plans were compared", plans)
	}
}

func TestAPlanHasItsLevelsOnTheRightSidesAndPaysItsRisk(t *testing.T) {
	seen := map[swing.Setup]bool{}
	for seed := range uint64(12) {
		bars := walk(seed, 500)
		s := swing.Read(bars, chart.DefaultThresholds)
		for i := 60; i < len(bars); i++ {
			for _, p := range s.Plans(i) {
				seen[p.Setup] = true
				up := p.Direction == chart.Bullish
				if up != (p.Stop < p.Entry && p.Entry < p.Target) || !up && !(p.Target < p.Entry && p.Entry < p.Stop) || p.Target <= 0 {
					t.Fatalf("levels of %+v", p)
				}
				if up && p.Entry <= bars[i].High || !up && p.Entry >= bars[i].Low {
					t.Fatalf("the entry of %+v is not beyond the session %+v", p, bars[i])
				}
				if p.RewardRisk() < swing.MinReward {
					t.Fatalf("%+v earns %v risks", p, p.RewardRisk())
				}
			}
		}
	}
	for _, s := range swing.Setups {
		if !seen[s] {
			t.Errorf("no plan of %s", s)
		}
	}
}

func TestTheRecordCountsClosedPlansOnceAtATime(t *testing.T) {
	bars := walk(3, 700)
	s := swing.Read(bars, chart.DefaultThresholds)
	record := s.Record()
	cases := 0
	for key, tally := range record {
		cases += tally.Cases
		if tally.Wins > tally.Cases || tally.Cases == 0 {
			t.Errorf("%+v: %+v", key, tally)
		}
	}
	// A plan takes at least a session, so the same setup cannot fill every day.
	if cases == 0 || cases > swing.HistorySessions {
		t.Errorf("%d cases", cases)
	}
}

func TestOddsLeanOnTheOtherSharesWhenTheShareHasFewCases(t *testing.T) {
	key := swing.KeyOf(buy)
	pool := swing.Record{key: {Cases: 200, Wins: 90, Gain: 60, Sessions: 900}}
	none := pool.Odds(key, swing.Tally{})
	if none.Rate == nil || math.Abs(*none.Rate-0.45) > 1e-9 || none.Cases != 200 || none.OwnCases != 0 || none.ToTarget != 10 {
		t.Errorf("without own cases: %+v", none)
	}
	few, many := pool.Odds(key, swing.Tally{Cases: 2, Wins: 2, Gain: 4}), pool.Odds(key, swing.Tally{Cases: 60, Wins: 60, Gain: 120})
	if !(*none.Rate < *few.Rate && *few.Rate < 0.55 && *many.Rate > 0.8) {
		t.Errorf("rates: none %v, few %v, many %v", *none.Rate, *few.Rate, *many.Rate)
	}
	if none.Losing() || few.OwnWins != 2 {
		t.Errorf("odds = %+v", few)
	}
	if losing := (swing.Record{key: {Cases: 200, Wins: 60, Gain: -10}}).Odds(key, swing.Tally{}); !losing.Losing() {
		t.Errorf("a loss on average is not told: %+v", losing)
	}
	small := (swing.Record{key: {Cases: swing.MinCases - 1, Wins: 1, Gain: -20}}).Odds(key, swing.Tally{})
	if small.Rate != nil || small.Losing() || small.Cases != swing.MinCases-1 {
		t.Errorf("a small sample tells nothing: %+v", small)
	}
}

// Prices without memory pay nobody: a record that gains on them would be
// reading the future or filling orders at prices nobody got.
func TestPlansOnPricesWithoutMemoryDoNotGain(t *testing.T) {
	total := swing.Tally{}
	for seed := range uint64(60) {
		r := rand.New(rand.NewPCG(seed, 99))
		price, prices := 50.0, make([]bar, 700)
		for i := range prices {
			b := bar{price, price, price, price}
			for range 40 {
				price *= math.Exp(r.NormFloat64()*0.0028 - 0.0028*0.0028/2)
				b[1], b[2], b[3] = max(b[1], price), min(b[2], price), price
			}
			prices[i] = b
		}
		for _, tally := range swing.Read(sessions(prices...), chart.DefaultThresholds).Record() {
			total.Cases, total.Wins, total.Gain = total.Cases+tally.Cases, total.Wins+tally.Wins, total.Gain+tally.Gain
		}
	}
	average := total.Gain / float64(total.Cases)
	t.Logf("%d cases, %.1f%% won, %.3f risks on average", total.Cases, 100*float64(total.Wins)/float64(total.Cases), average)
	if total.Cases < 1500 || average > 0.02 || average < -0.25 {
		t.Errorf("%d cases made %v risks on average", total.Cases, average)
	}
}

func TestAReadingListsOnlyPlansThatStillWaitForTheirEntry(t *testing.T) {
	ideas, missing := 0, map[swing.Cause]int{}
	pool := swing.Record{}
	var drafts []swing.Draft
	for seed := range uint64(80) {
		d := swing.Read(walk(seed, 400), chart.DefaultThresholds).Draft()
		drafts = append(drafts, d)
		pool.Add(d.Record)
	}
	for seed, d := range drafts {
		bars := walk(uint64(seed), 400)
		reading := d.Reading(pool)
		if (len(reading.Ideas) == 0) != (reading.Missing != nil) || reading.Close != bars[399].Close || !reading.Session.Equal(bars[399].Date) {
			t.Fatalf("reading = %+v", reading)
		}
		if reading.Missing != nil {
			missing[reading.Missing.Cause]++
		}
		for _, idea := range reading.Ideas {
			ideas++
			if idea.Odds.Losing() || !idea.ValidUntil.After(reading.Session) ||
				idea.ValidUntil.After(calendar.SessionsAfter(reading.Session, swing.EntrySessions)) || len(idea.Signs) == 0 {
				t.Errorf("idea = %+v", idea)
			}
			at := 0
			for i := range bars {
				if bars[i].Date.Equal(idea.Date) {
					at = i
				}
			}
			if got := idea.Plan.Play(bars, at); got.End != swing.Waiting {
				t.Errorf("%+v is %s", idea, got.End)
			}
		}
	}
	if ideas == 0 || missing[swing.NoSetup] == 0 {
		t.Errorf("%d ideas, missing %v", ideas, missing)
	}
}

func TestAShortHistoryIsNotRead(t *testing.T) {
	r := swing.Read(walk(1, 40), chart.DefaultThresholds).Draft().Reading(swing.Record{})
	if r.Missing == nil || r.Missing.Cause != swing.ShortHistory {
		t.Errorf("reading = %+v", r)
	}
}

func TestTheSurestIdeaComesFirst(t *testing.T) {
	idea := func(rate *float64, cases int, setup swing.Setup, d chart.Direction) swing.Idea {
		return swing.Idea{Plan: swing.Plan{Setup: setup, Direction: d}, Odds: swing.Odds{Rate: rate, Average: rate, Cases: cases}}
	}
	low, high, small := idea(new(0.4), 90, swing.Trend, chart.Bullish), idea(new(0.5), 40, swing.Reversal, chart.Bearish), idea(nil, 12, swing.Trend, chart.Bullish)
	r := swing.Reading{Ideas: []swing.Idea{small, low, high}}
	if best := r.Best(swing.Filter{}); best == nil || best.Setup != swing.Reversal {
		t.Errorf("best = %+v", best)
	}
	if best := r.Best(swing.Filter{Direction: chart.Bullish}); best == nil || best.Odds.Cases != 90 {
		t.Errorf("best purchase = %+v", best)
	}
	if best := r.Best(swing.Filter{Setup: swing.RangeEdge}); best != nil {
		t.Errorf("no such setup: %+v", best)
	}
	if swing.Compare(&high, &low) >= 0 || swing.Compare(&low, &small) >= 0 || swing.Compare(&small, nil) >= 0 {
		t.Error("the order is the highest rate, then small samples, then none")
	}
}

func BenchmarkRead(b *testing.B) {
	bars := walk(1, swing.Bars)
	for b.Loop() {
		swing.Read(bars, chart.DefaultThresholds).Record()
	}
}
