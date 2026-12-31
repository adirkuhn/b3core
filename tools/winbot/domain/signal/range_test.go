package signal_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// morning is minute bars from nine: one each minute, the bar of minute i
// ranging from 1000+i to 1100+i.
func morning(minutes int) []market.Bar {
	out := make([]market.Bar, minutes)
	for i := range out {
		p := market.Points(1000 + i)
		out[i] = minute(nine.Add(time.Duration(i)*time.Minute), p+50, p+100, p, p+50)
	}
	return out
}

func TestTheRangeIsTheHighAndLowOfItsWindowOnceItClosed(t *testing.T) {
	from, to := nine.Add(time.Hour), nine.Add(90*time.Minute)
	high, low, ok := signal.RangeOf(morning(91), from, to)
	if !ok || low != 1060 || high != 1189 {
		t.Errorf("RangeOf() = %d-%d %v, want 1060-1189 from the bars of 10:00 to 10:29", low, high, ok)
	}
	if _, _, ok := signal.RangeOf(morning(90), from, to); ok {
		t.Error("the range was known before a bar of 10:30 closed")
	}
	if _, _, ok := signal.RangeOf(morning(50), from, to); ok {
		t.Error("a range of no bars was known")
	}
}

func TestTheOpeningRangeBreaksTheRangeOfItsLevels(t *testing.T) {
	session := morning(120)
	lv := signal.Levels{RangeOwn: true, RangeHigh: 1189, RangeLow: 1060}
	last := func(close market.Points) []market.Bar {
		return append(calm(40, 1100, nine.Add(2*time.Hour)), minute(nine.Add(2*time.Hour), close, close+5, close-5, close))
	}
	in := func(bars []market.Bar, lv signal.Levels) signal.Direction {
		got := signal.Assess(signal.Input{Bars: map[market.Timeframe][]market.Bar{market.M1: bars}, Session: session, Levels: lv},
			signal.Rules{Frames: map[market.Timeframe][]signal.Check{market.M1: {signal.OpeningRange}}})
		return got.Frames[0].Votes[0].Direction
	}
	if got := in(last(1200), lv); got != signal.Long {
		t.Errorf("over the range of the levels: %s", got)
	}
	if got := in(last(1050), lv); got != signal.Short {
		t.Errorf("under the range of the levels: %s", got)
	}
	if got := in(last(1150), lv); got != signal.None {
		t.Errorf("inside the range of the levels: %s", got)
	}
	if got := in(last(1200), signal.Levels{RangeOwn: true}); got != signal.None {
		t.Errorf("before the range of the levels closed: %s", got)
	}
}
