package signal

import (
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// The signs of the levels of the day.
const (
	// LevelBreak: the last bar closed over a level of the day it closed
	// under before, or under one it closed over.
	LevelBreak Check = "level_break"
	// LevelReject: the last bar reached a level of the day from under it
	// and closed back under, or from over it and closed back over: it points
	// back from the level.
	LevelReject Check = "level_reject"
	// UpBar: the last bar made a higher high and a higher low than the bar
	// before, or a lower high and a lower low (a down bar).
	UpBar Check = "upbar"
	// UpBarClose: the last bar closed over the close before and over its
	// open, or under both (a down bar).
	UpBarClose Check = "upbar_close"
	// Just: the last bar broke the bottom of the bars before it with the
	// price far under the close of yesterday, a buy of a bottom most breaks
	// of which are false; or broke their top far over it, a sell. It never
	// buys a top nor sells a bottom.
	Just Check = "just"
	// LevelBar: one of the two bars before the last touched a level of the
	// day it came to from over it, a support, and the last is an up bar
	// closed over it, whether the touch broke it or not: a buy. Or the
	// mirror at a resistance with a down bar: a sell.
	LevelBar Check = "level_bar"
)

// JustRule tunes the sign just: the least change from the close of
// yesterday, in percent; the bars before the last whose bottom or top it
// breaks; and, with Confirm, a close back over the bottom broken, or under
// the top, so that the break was false.
type JustRule struct {
	Percent float64
	Bars    int
	Confirm bool
}

// justBars are the bars a bottom or top is of when the rule names none.
const justBars = 12

func just(bars []market.Bar, lv Levels, rule JustRule) (Direction, string) {
	if lv.PrevClose <= 0 || len(bars) < 2 {
		return None, "no close of yesterday"
	}
	n := rule.Bars
	if n <= 0 {
		n = justBars
	}
	last := bars[len(bars)-1]
	before := bars[max(0, len(bars)-1-n) : len(bars)-1]
	floor, roof := before[0].Low, before[0].High
	for _, b := range before {
		floor, roof = min(floor, b.Low), max(roof, b.High)
	}
	change := float64(last.Close-lv.PrevClose) / float64(lv.PrevClose) * 100
	switch {
	case last.Low < floor && change <= -rule.Percent && (!rule.Confirm || last.Close > floor):
		return Long, fmt.Sprintf("broke the bottom %d, %.2f%% from yesterday", floor, change)
	case last.High > roof && change >= rule.Percent && (!rule.Confirm || last.Close < roof):
		return Short, fmt.Sprintf("broke the top %d, %.2f%% from yesterday", roof, change)
	}
	return None, fmt.Sprintf("%.2f%% from yesterday, bottom %d, top %d", change, floor, roof)
}

// Levels are the prices of the day trades break or turn at: the high and low
// of the session before and of the first candle of today. Zero is unknown.
type Levels struct {
	PrevHigh, PrevLow   market.Points
	FirstHigh, FirstLow market.Points
	// PrevClose is the last close of the session before, which is no level
	// to aim at.
	PrevClose market.Points
	// RangeHigh and RangeLow are the range the sign orb breaks, when
	// RangeOwn: 0 until it closed. Without RangeOwn the sign reads the first
	// openingMinutes of the session.
	RangeOwn            bool
	RangeHigh, RangeLow market.Points
}

// RangeMid is the middle of the range, down to the tick, or 0 when it is
// not known.
func (l Levels) RangeMid() market.Points {
	if l.RangeHigh <= 0 || l.RangeLow <= 0 {
		return 0
	}
	return market.RoundDown((l.RangeHigh + l.RangeLow) / 2)
}

// RangeOf is the high and low of the bars that start from from and before
// to, known once a bar from to on closed.
func RangeOf(session []market.Bar, from, to time.Time) (high, low market.Points, ok bool) {
	for _, b := range session {
		if b.Start.Before(from) {
			continue
		}
		if !b.Start.Before(to) {
			return high, low, low > 0
		}
		if low == 0 || b.Low < low {
			low = b.Low
		}
		high = max(high, b.High)
	}
	return 0, 0, false
}

// FirstMid is the middle of the first candle, down to the tick, or 0 when
// the candle is not known.
func (l Levels) FirstMid() market.Points {
	if l.FirstHigh <= 0 || l.FirstLow <= 0 {
		return 0
	}
	return market.RoundDown((l.FirstHigh + l.FirstLow) / 2)
}

// All is the levels known.
func (l Levels) All() []market.Points {
	var out []market.Points
	for _, p := range []market.Points{l.PrevHigh, l.PrevLow, l.FirstHigh, l.FirstLow} {
		if p > 0 {
			out = append(out, p)
		}
	}
	return out
}

// FirstCandle is the high and low of the first frame of the session, from
// its minute bars, once that frame is over.
func FirstCandle(session []market.Bar, frame market.Timeframe) (high, low market.Points, ok bool) {
	if len(session) == 0 {
		return 0, 0, false
	}
	end := session[0].Start.Add(frame.Duration())
	for _, b := range session {
		if !b.Start.Before(end) {
			return high, low, true
		}
		if high == 0 || b.High > high {
			high = b.High
		}
		if low == 0 || b.Low < low {
			low = b.Low
		}
	}
	return 0, 0, false
}

// PreviousClose is the last close of the last session before today, the day
// of each bar told by dayOf.
func PreviousClose(bars []market.Bar, dayOf func(time.Time) string, today string) (market.Points, bool) {
	for i := len(bars) - 1; i >= 0; i-- {
		if dayOf(bars[i].Start) < today {
			return bars[i].Close, true
		}
	}
	return 0, false
}

// PreviousDay is the high and low of the bars of the last session before
// today, the day of each bar told by dayOf.
func PreviousDay(bars []market.Bar, dayOf func(time.Time) string, today string) (high, low market.Points, ok bool) {
	prev := ""
	for i := len(bars) - 1; i >= 0; i-- {
		day := dayOf(bars[i].Start)
		switch {
		case day >= today:
			continue
		case prev == "":
			prev = day
		case day != prev:
			return high, low, true
		}
		if high == 0 || bars[i].High > high {
			high = bars[i].High
		}
		if low == 0 || bars[i].Low < low {
			low = bars[i].Low
		}
	}
	return high, low, prev != ""
}

func levelBreak(bars []market.Bar, lv Levels) (Direction, string) {
	before, last := bars[len(bars)-2], bars[len(bars)-1]
	var up, down []market.Points
	for _, l := range lv.All() {
		switch {
		case before.Close <= l && last.Close > l:
			up = append(up, l)
		case before.Close >= l && last.Close < l:
			down = append(down, l)
		}
	}
	return levelVoteOf(up, down, "closed over", "closed under", last)
}

func levelReject(bars []market.Bar, lv Levels) (Direction, string) {
	before, last := bars[len(bars)-2], bars[len(bars)-1]
	var up, down []market.Points
	for _, l := range lv.All() {
		switch {
		case before.Close < l && last.High >= l && last.Close < l:
			down = append(down, l)
		case before.Close > l && last.Low <= l && last.Close > l:
			up = append(up, l)
		}
	}
	return levelVoteOf(up, down, "held over", "turned under", last)
}

func upBar(bars []market.Bar) (Direction, string) {
	before, last := bars[len(bars)-2], bars[len(bars)-1]
	switch {
	case last.High > before.High && last.Low > before.Low:
		return Long, fmt.Sprintf("up bar: high %d and low %d over %d and %d", last.High, last.Low, before.High, before.Low)
	case last.High < before.High && last.Low < before.Low:
		return Short, fmt.Sprintf("down bar: high %d and low %d under %d and %d", last.High, last.Low, before.High, before.Low)
	}
	return None, "no up or down bar"
}

func upBarClose(bars []market.Bar) (Direction, string) {
	before, last := bars[len(bars)-2], bars[len(bars)-1]
	switch {
	case last.Close > before.Close && last.Close > last.Open:
		return Long, fmt.Sprintf("up bar: closed %d over %d and its open", last.Close, before.Close)
	case last.Close < before.Close && last.Close < last.Open:
		return Short, fmt.Sprintf("down bar: closed %d under %d and its open", last.Close, before.Close)
	}
	return None, "no up or down close"
}

func levelBar(bars []market.Bar, lv Levels) (Direction, string) {
	if len(bars) < 4 {
		return None, "too few bars"
	}
	n := len(bars)
	before, last := bars[n-2], bars[n-1]
	up := last.High > before.High && last.Low > before.Low
	down := last.High < before.High && last.Low < before.Low
	touched := func(l market.Points, support bool) bool {
		for j := n - 3; j <= n-2; j++ {
			from := bars[j-1].Close
			if support && bars[j].Low <= l && from > l || !support && bars[j].High >= l && from < l {
				return true
			}
		}
		return false
	}
	for _, l := range lv.All() {
		switch {
		case up && last.Close > l && touched(l, true):
			return Long, fmt.Sprintf("up bar over the support %d it touched", l)
		case down && last.Close < l && touched(l, false):
			return Short, fmt.Sprintf("down bar under the resistance %d it touched", l)
		}
	}
	return None, "no bar off a level touched"
}

func levelVoteOf(up, down []market.Points, upSays, downSays string, last market.Bar) (Direction, string) {
	switch {
	case len(up) > 0 && len(down) == 0:
		return Long, fmt.Sprintf("%s %d, close %d", upSays, up[0], last.Close)
	case len(down) > 0 && len(up) == 0:
		return Short, fmt.Sprintf("%s %d, close %d", downSays, down[0], last.Close)
	}
	return None, fmt.Sprintf("no level, close %d", last.Close)
}
