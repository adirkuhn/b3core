package strategy_test

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// everyIdea is one idea of each structure that the suggestions make, from
// the situations that the tests of each structure build.
func everyIdea() []strategy.Idea {
	cheaperPut := func(s strategy.Situation) strategy.Situation {
		for i, o := range s.Options {
			if o.Kind == pricing.Put && o.Strike == 41 {
				s.Options[i].Close -= 0.002
			}
		}
		return s
	}
	// A box trades at the book, here at the closes, and lends above the Selic
	// net of its fees when the put above the price trades cheap.
	cheapBox := func(s strategy.Situation) strategy.Situation {
		for i, o := range s.Options {
			if o.Kind == pricing.Put && o.Strike == 41 {
				s.Options[i].Close -= 0.01
			}
		}
		for i := range s.Options {
			bid, ask := s.Options[i].Close, s.Options[i].Close
			s.Options[i].Bid, s.Options[i].Ask = &bid, &ask
		}
		return s
	}
	farMove := func(s strategy.Situation) strategy.Situation {
		s.Chart.Indicators.ATR = new(5.0)
		return s
	}
	goodCompany := func(s strategy.Situation) strategy.Situation {
		s = premiumOn(withFebruary(s))
		s.Quality = quality(5, 6)
		return s
	}
	badCompany := func(s strategy.Situation) strategy.Situation {
		s = premiumOn(withFebruary(s))
		s.Quality = quality(1, 6)
		return s
	}
	beforeResults := func(s strategy.Situation) strategy.Situation {
		s.Release = new(calendar.SessionsAfter(s.Date, 2))
		return s
	}
	beforeCopom := func(s strategy.Situation) strategy.Situation {
		s.Calendar.SessionsToCopom = 10
		return s
	}
	variants := []func(strategy.Situation) strategy.Situation{
		func(s strategy.Situation) strategy.Situation { return s },
		skewed, cheaperPut, cheapBox, beforeResults, farMove, goodCompany, badCompany, beforeCopom, withLong, withLongBoth, nearFloor, nearCeiling,
		func(s strategy.Situation) strategy.Situation { return nearFloor(withLongBoth(s)) },
		func(s strategy.Situation) strategy.Situation { return nearCeiling(withLongBoth(s)) },
		func(s strategy.Situation) strategy.Situation { return skewed(farMove(s)) },
	}
	var out []strategy.Idea
	seen := map[strategy.Structure]bool{}
	for _, variant := range variants {
		for _, regime := range []chart.Regime{chart.Uptrend, chart.Downtrend, chart.Range} {
			for _, rank := range []float64{cheap, fair, rich} {
				for _, idea := range strategy.Suggest(variant(situation(regime, rank))) {
					if !seen[idea.Structure] {
						seen[idea.Structure] = true
						out = append(out, idea)
					}
				}
			}
		}
	}
	return out
}

// units is what a leg holds, negative when sold, counted here apart from the
// code under test.
func units(l strategy.Leg) float64 {
	if l.Side == strategy.Sell {
		return -float64(l.Quantity)
	}
	return float64(l.Quantity)
}

// worth is what one unit of a leg is worth at its expiry on a spot.
func worth(l strategy.Leg, spot float64) float64 {
	switch {
	case l.Instrument == strategy.Stock:
		return spot
	case l.Later != nil:
		kind := pricing.Call
		if l.Instrument == strategy.Put {
			kind = pricing.Put
		}
		return pricing.Option{Kind: kind, Spot: spot, Strike: l.Strike, Years: l.Later.Years, Rate: l.Later.Rate}.Price(l.Later.Volatility)
	case l.Instrument == strategy.Call:
		return math.Max(spot-l.Strike, 0)
	default:
		return math.Max(l.Strike-spot, 0)
	}
}

func net(legs strategy.Position, prices []float64) float64 {
	var sum float64
	for i, l := range legs {
		sum += units(l) * prices[i]
	}
	return sum
}

// month is a walk of the share to a price on the expiry, with a dividend
// paid on an ex-date on the way, or none.
type month struct {
	end, dividend float64
	ex            time.Time
}

// paid is the dividend whose ex-date is on or before a session.
func (m month) paid(d time.Time) float64 {
	if m.dividend > 0 && !d.Before(m.ex) {
		return m.dividend
	}
	return 0
}

// cut is a leg with its strike cut by the dividends paid by a session.
func (m month) cut(l strategy.Leg, d time.Time) strategy.Leg {
	if l.Instrument != strategy.Stock {
		l.Strike -= m.paid(d)
	}
	return l
}

// path walks the share from 40 on the entry to the end on the expiry, with a
// wave on the way, one price per session, less the dividend from its ex-date.
func path(from, to time.Time, m month) map[time.Time]float64 {
	spots := map[time.Time]float64{}
	total := float64(calendar.SessionsBetween(from, to))
	for d, i := from, 0.0; !d.After(to); d, i = calendar.NextSession(d), i+1 {
		spots[d] = 40 + (m.end-40)*i/total + 1.5*math.Sin(i/3) - m.paid(d)
	}
	spots[to] = m.end
	return spots
}

// closes trade every leg on every session at its intrinsic value and a time
// value that fades to the expiry, except the first option, which trades only
// every other session.
func closes(legs strategy.Position, spots map[time.Time]float64, from, to time.Time, m month) []strategy.LegClose {
	var out []strategy.LegClose
	total := float64(calendar.SessionsBetween(from, to))
	first := slices.IndexFunc(legs, func(l strategy.Leg) bool { return l.Instrument != strategy.Stock })
	for d, i := from, 0; !d.After(to); d, i = calendar.NextSession(d), i+1 {
		left := float64(calendar.SessionsBetween(d, to)) / total
		for n, l := range legs {
			if l.Instrument == strategy.Stock || (n == first && i%2 == 1) {
				continue
			}
			cut := m.cut(l, d)
			price := worth(strategy.Leg{Instrument: l.Instrument, Strike: cut.Strike}, spots[d]) + 0.6*left
			if l.Later != nil {
				price += 1
			}
			out = append(out, strategy.LegClose{Ticker: l.Ticker, Date: d, Close: price, Strike: cut.Strike})
		}
	}
	return out
}

// TestTheBacktestAddsUpForEveryStructure checks the sums of the backtest of
// every structure on a rise, a fall and a flat month, apart from the code
// under test: the net price of each session, the profit of the exit and the
// payoff of each leg at the expiry.
func TestTheBacktestAddsUpForEveryStructure(t *testing.T) {
	ideas := everyIdea()
	// Every structure but the custom one, which only a user builds.
	if len(ideas) < 48 {
		t.Fatalf("only %d structures: %v", len(ideas), structures(ideas))
	}
	for _, idea := range ideas {
		for i := range idea.Legs {
			if idea.Legs[i].Instrument != strategy.Stock {
				idea.Legs[i].Ticker = fmt.Sprintf("LEG%d", i)
			}
		}
		var cost float64
		for _, l := range idea.Legs {
			cost += units(l) * l.Price
		}
		if !near(cost, idea.Legs.Cost()) {
			t.Errorf("%s: cost %v, want %v", idea.Structure, idea.Legs.Cost(), cost)
		}
		var shares float64
		for _, l := range idea.Legs {
			if l.Instrument == strategy.Stock {
				shares += units(l)
			}
		}
		// The ex-date falls on a session on which every option trades.
		ex := calendar.SessionsAfter(friday, 6)
		var runs []strategy.Run
		for _, m := range []month{{end: 46}, {end: 34}, {end: 40}, {end: 40, dividend: 0.8, ex: ex}, {end: 34, dividend: 0.8, ex: ex}} {
			end := m.end
			spots := path(friday, idea.Expiry, m)
			run := strategy.Simulate(idea, friday, strategy.SymbolOf(idea.Legs, closes(idea.Legs, spots, friday, idea.Expiry, m), spots))
			runs = append(runs, run)
			name := fmt.Sprintf("%s to %v with a dividend of %v", idea.Structure, end, m.dividend)

			for _, p := range run.Series {
				if !near(p.Value, net(idea.Legs, p.Legs)) {
					t.Errorf("%s on %s: value %v, legs %v", name, p.Date.Format(time.DateOnly), p.Value, p.Legs)
				}
				for i, l := range idea.Legs {
					switch {
					case l.Instrument == strategy.Stock && p.Legs[i] != p.Spot,
						l.Instrument == strategy.Call && p.Legs[i] > p.Spot+1e-9,
						l.Instrument == strategy.Put && p.Legs[i] > l.Strike+1e-9,
						p.Legs[i] < 0:
						t.Errorf("%s on %s: leg %d priced %v with the share at %v", name, p.Date.Format(time.DateOnly), i, p.Legs[i], p.Spot)
					}
				}
			}

			hold := run.Hold
			if hold == nil || !hold.Date.Equal(idea.Expiry) || hold.Spot != end {
				t.Fatalf("%s: hold = %+v", name, hold)
			}
			for i, l := range idea.Legs {
				if w := worth(m.cut(l, idea.Expiry), end); !near(hold.Legs[i], w) {
					t.Errorf("%s: leg %d worth %v at the expiry, want %v", name, i, hold.Legs[i], w)
				}
			}
			received := shares * m.dividend
			if !near(hold.Dividends, received) || !near(hold.Value, net(idea.Legs, hold.Legs)+received) || !near(hold.Profit, hold.Value-cost) {
				t.Errorf("%s: hold value %v, profit %v, dividends %v, cost %v", name, hold.Value, hold.Profit, hold.Dividends, cost)
			}
			if m.dividend == 0 && !near(hold.Profit, idea.Legs.ProfitAt(end)) {
				t.Errorf("%s: hold profit %v, want %v", name, hold.Profit, idea.Legs.ProfitAt(end))
			}
			// A rate trade exercised is worth its strike of the entry: the cut
			// strike and the dividend received.
			if idea.Structure == strategy.RateTrade && end >= idea.Legs[1].Strike && !near(hold.Value, idea.Legs[1].Strike) {
				t.Errorf("%s: exercised for %v, want the strike %v", name, hold.Value, idea.Legs[1].Strike)
			}
			if loss, limited := idea.Legs.MaxLoss(); limited && hold.Profit < -loss-1e-6 {
				t.Errorf("%s: lost %v, more than its max loss %v", name, -hold.Profit, loss)
			}
			if best, limited := idea.Legs.MaxProfit(); limited && hold.Profit > best+1e-6 {
				t.Errorf("%s: earned %v, more than its max profit %v", name, hold.Profit, best)
			}
			for i, fate := range run.Fates(idea.Legs) {
				l := idea.Legs[i]
				want := strategy.Worthless
				switch {
				case l.Instrument == strategy.Stock:
					want = strategy.FateShare
				case l.Later != nil:
					want = strategy.FateLater
				case worth(m.cut(l, idea.Expiry), end) > 0:
					want = strategy.Exercised
				}
				if fate != want {
					t.Errorf("%s: leg %d %s, want %s", name, i, fate, want)
				}
			}

			exit := run.Exit
			kept := shares * m.paid(exit.Date)
			if !near(exit.Dividends, kept) || !near(exit.Value, net(idea.Legs, exit.Legs)+kept) || !near(exit.Profit, exit.Value-cost) {
				t.Errorf("%s: exit value %v, profit %v, dividends %v, legs %v", name, exit.Value, exit.Profit, exit.Dividends, exit.Legs)
			}
			if exit.Date.After(idea.Expiry) || exit.Spot != spots[exit.Date] {
				t.Errorf("%s: exit = %+v", name, exit)
			}
			switch exit.Reason {
			case strategy.ExitExpiry:
				if exit.Settlement.Profit != hold.Profit {
					t.Errorf("%s: at the expiry the exit %v is the hold %v", name, exit.Profit, hold.Profit)
				}
			case strategy.ExitBy:
				if idea.Plan == nil || exit.Date.Before(idea.Plan.ExitBy) {
					t.Errorf("%s: left on %s, before the plan", name, exit.Date.Format(time.DateOnly))
				}
			case strategy.ExitStop:
				l := idea.Levels
				if !(l.StopLower != nil && exit.Spot <= *l.StopLower) && !(l.StopUpper != nil && exit.Spot >= *l.StopUpper) {
					t.Errorf("%s: stopped at %v, levels %+v", name, exit.Spot, l)
				}
			case strategy.ExitOpen:
				t.Errorf("%s: still open after the expiry", name)
			}
			if idea.Structure == strategy.RateTrade || idea.Structure == strategy.Box {
				if exit.Reason != strategy.ExitExpiry {
					t.Errorf("%s: left by %s before it was exercised", name, exit.Reason)
				}
			}
		}

		tally := strategy.TallyOf(runs)
		var profit float64
		wins := 0
		for _, r := range runs {
			profit += r.Exit.Profit
			if r.Exit.Profit > 0 {
				wins++
			}
		}
		if tally.Runs != len(runs) || tally.Wins != wins || !near(tally.Profit, profit) {
			t.Errorf("%s: tally %+v, want %d runs, %d wins, profit %v", idea.Structure, tally, len(runs), wins, profit)
		}
	}
}
