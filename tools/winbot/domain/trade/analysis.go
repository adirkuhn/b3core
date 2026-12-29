package trade

import (
	"fmt"
	"sort"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// Group is the stats of the trades that share a key.
type Group struct {
	Key   string
	Stats Stats
}

// Analysis splits the trades to show what works and what does not.
type Analysis struct {
	ByExit, ByHour, BySide, ByConfidence []Group
	// LosersUpOneR counts the losing trades that were a full risk in profit
	// first: a sign that the target is too far or the exit too late.
	LosersUpOneR int
	// LoserFavorableR is how far losers went in favour, and WinnerAdverseR
	// how far winners went against, on average, in units of the stop.
	LoserFavorableR, WinnerAdverseR float64
	AverageMinutes                  float64
}

// Analyze the trades, the oldest first; hours are read in loc.
func Analyze(trades []Trade, loc *time.Location) Analysis {
	var a Analysis
	a.ByExit = groupBy(trades, func(t Trade) string { return string(t.ExitReason) })
	a.ByHour = groupBy(trades, func(t Trade) string { return fmt.Sprintf("%02dh", t.OpenedAt.In(loc).Hour()) })
	a.BySide = groupBy(trades, func(t Trade) string {
		if t.Plan.Side == signal.Short {
			return "short"
		}
		return "long"
	})
	a.ByConfidence = groupBy(trades, func(t Trade) string {
		if t.Context == nil || t.Context.Advice == nil {
			return "no advice"
		}
		low := t.Context.Advice.Confidence / 5 * 5
		return fmt.Sprintf("%d-%d%%", low, min(low+4, 100))
	})
	var losers, winners int
	var minutes float64
	for _, t := range trades {
		minutes += t.ClosedAt.Sub(t.OpenedAt).Minutes()
		stop := t.Plan.StopPoints()
		if stop <= 0 {
			continue
		}
		if t.Win() {
			winners++
			a.WinnerAdverseR += ratio(t.MaxAdverse, stop)
			continue
		}
		losers++
		a.LoserFavorableR += ratio(t.MaxFavorable, stop)
		if t.MaxFavorable >= stop {
			a.LosersUpOneR++
		}
	}
	if losers > 0 {
		a.LoserFavorableR /= float64(losers)
	}
	if winners > 0 {
		a.WinnerAdverseR /= float64(winners)
	}
	if len(trades) > 0 {
		a.AverageMinutes = minutes / float64(len(trades))
	}
	return a
}

func ratio(p, stop market.Points) float64 { return float64(p) / float64(stop) }

func groupBy(trades []Trade, key func(Trade) string) []Group {
	split := map[string][]Trade{}
	for _, t := range trades {
		k := key(t)
		split[k] = append(split[k], t)
	}
	out := make([]Group, 0, len(split))
	for k, ts := range split {
		out = append(out, Group{Key: k, Stats: Summarize(ts)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
