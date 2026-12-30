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
)

// Levels are the prices of the day trades break or turn at: the high and low
// of the session before and of the first candle of today. Zero is unknown.
type Levels struct {
	PrevHigh, PrevLow   market.Points
	FirstHigh, FirstLow market.Points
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

func levelVoteOf(up, down []market.Points, upSays, downSays string, last market.Bar) (Direction, string) {
	switch {
	case len(up) > 0 && len(down) == 0:
		return Long, fmt.Sprintf("%s %d, close %d", upSays, up[0], last.Close)
	case len(down) > 0 && len(up) == 0:
		return Short, fmt.Sprintf("%s %d, close %d", downSays, down[0], last.Close)
	}
	return None, fmt.Sprintf("no level, close %d", last.Close)
}
