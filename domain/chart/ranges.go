package chart

// Extremes are the lowest and highest prices of the last sessions.
type Extremes struct {
	Sessions  int
	Low, High float64
}

// rangeSessions are the lengths of the ranges, from about a month to a year.
var rangeSessions = []int{levelBars, confirmBars, 100, 200}

// confirmBars is the range that must agree with the edge of a sideways entry.
const confirmBars = 50

// Ranges are the extremes of the last 20, 50, 100 and 200 sessions. Those
// longer than the history are left out.
func Ranges(bars []Bar) []Extremes {
	var out []Extremes
	for _, n := range rangeSessions {
		if len(bars) < n {
			break
		}
		low, high := extremes(bars[len(bars)-n:])
		out = append(out, Extremes{n, low, high})
	}
	return out
}

// minRoom is how many times the risk the way to the other edge must be.
const minRoom = 2

// decideSideways enters near an edge of the 20-session range when the
// 50-session one has it too, and the other edge is far enough. A usual day's
// move (ATR) is the least risk, because a closer stop would be noise.
func decideSideways(a Analysis, close, atr float64) Decision {
	toSupport, toResistance := close-a.Support, a.Resistance-close
	near, far := toSupport, toResistance
	enter, weak := Decision{Enter, Bullish, NearSupport, new(a.Support), 0}, WeakSupport
	edge := func(e Extremes) (price, beyond float64) { return e.Low, a.Support - e.Low }
	if toSupport > atr {
		near, far = toResistance, toSupport
		enter, weak = Decision{Enter, Bearish, NearResistance, new(a.Resistance), 0}, WeakResistance
		edge = func(e Extremes) (price, beyond float64) { return e.High, e.High - a.Resistance }
	}
	switch {
	case near > atr:
		return Decision{Action: Wait, Reason: MidRange}
	case far < minRoom*max(near, atr):
		return Decision{Action: Wait, Reason: LittleRoom}
	}
	for _, e := range a.Ranges {
		price, beyond := edge(e)
		if beyond <= atr {
			enter.Held = e.Sessions
		} else if e.Sessions == confirmBars {
			return Decision{Action: Wait, Direction: enter.Direction, Reason: weak, Trigger: new(price)}
		}
	}
	return enter
}
