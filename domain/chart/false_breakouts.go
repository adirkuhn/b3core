package chart

const (
	// falseBreakoutLookback is how many sessions the broken high, or low,
	// covers.
	falseBreakoutLookback = 60
	// falseBreakoutSessions is how many sessions, the breakout included, the
	// close may take to come back inside.
	falseBreakoutSessions = 3
)

// FalseBreakout is a high above the highest high of the last 60 sessions, or
// a low below the lowest low, followed within three sessions by a close back
// inside ("rompimento falso"). Tops often come from them, so the move turns.
const FalseBreakout SetupName = "false_breakout"

// FalseBreakouts returns the false breakouts over the bars, oldest first. The
// level of a bearish one is the lowest low from the breakout to the close back
// inside, and a close below it confirms; a bullish one is the mirror.
func FalseBreakouts(bars []Bar) []Setup {
	var out []Setup
	last := -falseBreakoutSessions
	for b := falseBreakoutLookback; b < len(bars); b++ {
		if b-last < falseBreakoutSessions {
			continue
		}
		high, low := bars[b-falseBreakoutLookback].High, bars[b-falseBreakoutLookback].Low
		for _, bar := range bars[b-falseBreakoutLookback : b] {
			high, low = max(high, bar.High), min(low, bar.Low)
		}
		if s, ok := falseBreakout(bars, b, high, true); ok {
			out, last = append(out, s), b
		} else if s, ok := falseBreakout(bars, b, low, false); ok {
			out, last = append(out, s), b
		}
	}
	return out
}

// falseBreakout tells whether session b broke the level and a close came back
// inside it within falseBreakoutSessions sessions.
func falseBreakout(bars []Bar, b int, level float64, top bool) (Setup, bool) {
	if top && bars[b].High <= level || !top && bars[b].Low >= level {
		return Setup{}, false
	}
	extreme := bars[b].Low
	if !top {
		extreme = bars[b].High
	}
	for i := b; i < len(bars) && i < b+falseBreakoutSessions; i++ {
		if top {
			extreme = min(extreme, bars[i].Low)
		} else {
			extreme = max(extreme, bars[i].High)
		}
		if top && bars[i].Close < level || !top && bars[i].Close > level {
			direction := Bearish
			if !top {
				direction = Bullish
			}
			status, on := confirmed(bars, i, extreme, !top)
			return Setup{Name: FalseBreakout, Direction: direction, Date: bars[i].Date, Level: new(extreme), Status: status,
				ConfirmedOn: on}, true
		}
	}
	return Setup{}, false
}
