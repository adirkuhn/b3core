package chart

import (
	"math"
	"slices"
)

// Watch is what to observe after a decision with a direction: the close that
// confirms it, where it aims and where it fails, the closes that turn the
// horizons against it, and what the same decision did before on this share.
// It tells no date: the history says how long the earlier ones took.
type Watch struct {
	// Confirm is the close that confirms the decision: beyond the last bar of
	// an entry, or the trigger of a wait.
	Confirm float64
	// Target is the nearest level beyond half a usual day, or two usual days
	// away when no level is (Projected).
	Target    float64
	Projected bool
	// Stop is where the idea fails.
	Stop       *float64
	RewardRisk *float64
	// Pace is how many usual days (ATR) the target is from the close.
	Pace int
	// Turns are the closes that bring each horizon against the decision back
	// to the side of its average.
	Turns []Turn
	// History is what the same decision did in the earlier sessions.
	History     *History
	VolumeRatio *float64
	RSI         float64
}

// Turn is the close at which a horizon stops going against a decision: the
// price crosses its average, which turns one of its three votes.
type Turn struct {
	Horizon Horizon
	Price   float64
}

// History counts the episodes of a decision, each from its first session, and
// how many reached the target or the stop first within HistoryAhead sessions.
type History struct {
	Episodes, Target, Stop int
	// ToTarget and ToStop are the median sessions to each, nil without any.
	ToTarget, ToStop *int
}

const (
	// HistorySessions is how far back the same decision is looked for.
	HistorySessions = 500
	// HistoryAhead is how long an episode has to reach its target or stop.
	HistoryAhead = 40
	// historyWindow is the bars each earlier session is analysed with.
	historyWindow = 120
)

// WatchOf returns nil for a decision without a direction.
func WatchOf(bars []Bar, a Analysis, horizons []HorizonAnalysis, t Thresholds) *Watch {
	w := watchOf(bars, a, horizons)
	if w == nil {
		return nil
	}
	d := a.Decision
	from := max(minBars-1, len(bars)-1-HistorySessions)
	h := history(bars, from, d.Direction, func(i int) (bool, float64, float64) {
		window := bars[max(0, i+1-historyWindow) : i+1]
		earlier, ok := Analyse(window, t)
		if !ok || earlier.Decision.Action != d.Action || earlier.Decision.Direction != d.Direction || earlier.Decision.Reason != d.Reason {
			return false, 0, 0
		}
		then := watchOf(window, earlier, nil)
		if then == nil || then.Stop == nil {
			return false, 0, 0
		}
		return true, then.Target, *then.Stop
	})
	w.History = &h
	return w
}

// watchOf is the watch without the history.
func watchOf(bars []Bar, a Analysis, horizons []HorizonAnalysis) *Watch {
	d, i := a.Decision, a.Indicators
	if d.Direction == "" || i.ATR == nil || len(bars) == 0 {
		return nil
	}
	last, atr := bars[len(bars)-1], *i.ATR
	up := d.Direction == Bullish
	w := &Watch{Turns: turns(d, horizons)}
	switch {
	case d.Action == Enter && up:
		w.Confirm = last.High
	case d.Action == Enter:
		w.Confirm = last.Low
	case d.Trigger != nil:
		w.Confirm = *d.Trigger
	default:
		w.Confirm = last.Close
	}
	if d.Action == Enter && d.Trigger != nil {
		w.Stop = new(*d.Trigger)
	} else if up {
		w.Stop = new(a.Support)
	} else {
		w.Stop = new(a.Resistance)
	}
	w.Target, w.Projected = target(last.Close, atr, up, a, horizons)
	if w.Stop != nil {
		if risk := math.Abs(last.Close - *w.Stop); risk > 0 && (*w.Stop < last.Close) == up {
			w.RewardRisk = new(math.Abs(w.Target-last.Close) / risk)
		}
	}
	if atr > 0 {
		w.Pace = int(math.Ceil(math.Abs(w.Target-last.Close)/atr - 1e-9))
	}
	if i.Volume != nil && i.VolumeAverage != nil && *i.VolumeAverage > 0 {
		w.VolumeRatio = new(*i.Volume / *i.VolumeAverage)
	}
	if i.RSI != nil {
		w.RSI = *i.RSI
	}
	return w
}

// target is the nearest level at least half a usual day beyond the close.
func target(close, atr float64, up bool, a Analysis, horizons []HorizonAnalysis) (float64, bool) {
	var levels []float64
	if up {
		levels = append(levels, a.Resistance)
	} else {
		levels = append(levels, a.Support)
	}
	for _, r := range a.Ranges {
		levels = append(levels, map[bool]float64{true: r.High, false: r.Low}[up])
	}
	for _, h := range horizons {
		for _, z := range h.Zones {
			levels = append(levels, map[bool]float64{true: z.Low, false: z.High}[up])
		}
	}
	best, found := 0.0, false
	for _, l := range levels {
		beyond := l >= close+atr/2
		if !up {
			beyond = l > 0 && l <= close-atr/2
		}
		if beyond && (!found || math.Abs(l-close) < math.Abs(best-close)) {
			best, found = l, true
		}
	}
	if found {
		return best, false
	}
	if up {
		return close + 2*atr, true
	}
	return math.Max(close-2*atr, 0), true
}

// turns are the closes that bring the horizons against a decision back to
// the side of their average. For an EMA, a close beyond the average stays
// beyond the new one; for an SMA, the close also replaces the oldest of its
// bars.
func turns(d Decision, horizons []HorizonAnalysis) []Turn {
	var out []Turn
	for _, h := range Against(d, horizons) {
		for _, a := range horizons {
			if a.Horizon != h {
				continue
			}
			price := a.AverageValue
			if n := horizonSpecs[h].length; a.Average != EMA21 && len(a.Bars) >= n && n > 1 {
				dropped := a.Bars[len(a.Bars)-n].Close
				price = (float64(n)*a.AverageValue - dropped) / float64(n-1)
			}
			out = append(out, Turn{Horizon: h, Price: price})
		}
	}
	return out
}

// history walks the sessions from from on. same tells whether a session holds
// the decision, with its target and stop then; a run of such sessions is one
// episode, from its first. The stop is checked first within a bar.
func history(bars []Bar, from int, direction Direction, same func(i int) (bool, float64, float64)) History {
	var h History
	var toTarget, toStop []int
	before := false
	for i := max(from, 0); i < len(bars)-1; i++ {
		ok, tgt, stop := same(i)
		start := ok && !before
		before = ok
		if !start {
			continue
		}
		h.Episodes++
		for j := i + 1; j < len(bars) && j <= i+HistoryAhead; j++ {
			b := bars[j]
			stopped, reached := b.Low <= stop, b.High >= tgt
			if direction == Bearish {
				stopped, reached = b.High >= stop, b.Low <= tgt
			}
			if stopped {
				h.Stop++
				toStop = append(toStop, j-i)
				break
			}
			if reached {
				h.Target++
				toTarget = append(toTarget, j-i)
				break
			}
		}
	}
	h.ToTarget, h.ToStop = median(toTarget), median(toStop)
	return h
}

func median(values []int) *int {
	if len(values) == 0 {
		return nil
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return new(sorted[(len(sorted)-1)/2])
}
