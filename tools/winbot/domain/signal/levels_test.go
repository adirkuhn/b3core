package signal_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

var nine = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC) // 09:00 in Brasília

func minute(at time.Time, open, high, low, close market.Points) market.Bar {
	return market.Bar{Start: at, Frame: market.M1, Open: open, High: high, Low: low, Close: close}
}

// calm is n quiet minute bars around a price, before the start given.
func calm(n int, price market.Points, end time.Time) []market.Bar {
	out := make([]market.Bar, n)
	for i := range out {
		out[i] = minute(end.Add(time.Duration(i-n)*time.Minute), price, price+5, price-5, price)
	}
	return out
}

// levelVote reads one sign of the minute bars ending in the two bars given,
// with the levels of the day.
func levelVote(check signal.Check, lv signal.Levels, before, last market.Bar) signal.Direction {
	bars := append(calm(40, before.Open, before.Start), before, last)
	in := signal.Input{Bars: map[market.Timeframe][]market.Bar{market.M1: bars}, Levels: lv}
	got := signal.Assess(in, signal.Rules{Frames: map[market.Timeframe][]signal.Check{market.M1: {check}}})
	return got.Frames[0].Votes[0].Direction
}

func TestTheFirstCandleIsTheHighAndLowOfTheFirstMinutesOnceTheyClosed(t *testing.T) {
	session := []market.Bar{
		minute(nine, 1000, 1010, 990, 1005),
		minute(nine.Add(time.Minute), 1005, 1030, 1000, 1020),
		minute(nine.Add(2*time.Minute), 1020, 1025, 980, 1000),
	}
	if _, _, ok := signal.FirstCandle(session, market.M5); ok {
		t.Error("the first 5 minutes are not over")
	}
	session = append(session, minute(nine.Add(5*time.Minute), 1000, 1100, 900, 1050))
	high, low, ok := signal.FirstCandle(session, market.M5)
	if !ok || high != 1030 || low != 980 {
		t.Errorf("first candle = %d %d %v", high, low, ok)
	}
	if high, low, ok := signal.FirstCandle(session, market.M1); !ok || high != 1010 || low != 990 {
		t.Errorf("first minute = %d %d %v", high, low, ok)
	}
}

func TestThePreviousDayIsTheHighAndLowOfTheLastSessionBeforeToday(t *testing.T) {
	day := func(t time.Time) string { return t.Add(-3 * time.Hour).Format(time.DateOnly) }
	bars := []market.Bar{
		{Start: nine.Add(-48 * time.Hour), High: 9000, Low: 100},
		{Start: nine.Add(-24 * time.Hour), High: 1200, Low: 1000},
		{Start: nine.Add(-20 * time.Hour), High: 1300, Low: 1100},
		{Start: nine, High: 5000, Low: 50},
	}
	high, low, ok := signal.PreviousDay(bars, day, day(nine))
	if !ok || high != 1300 || low != 1000 {
		t.Errorf("previous day = %d %d %v", high, low, ok)
	}
	if _, _, ok := signal.PreviousDay(bars[3:], day, day(nine)); ok {
		t.Error("a previous day was found in today alone")
	}
}

func TestALevelBrokenByTheCloseOfTheLastBarPointsTheWayOfTheBreak(t *testing.T) {
	lv := signal.Levels{FirstHigh: 1050, FirstLow: 950, PrevHigh: 1100, PrevLow: 900}
	at := nine.Add(time.Hour)
	cases := []struct {
		name         string
		before, last market.Bar
		want         signal.Direction
	}{
		{"over the first high", minute(at, 1040, 1048, 1035, 1045), minute(at.Add(time.Minute), 1045, 1060, 1044, 1055), signal.Long},
		{"under the low of yesterday", minute(at, 905, 910, 901, 902), minute(at.Add(time.Minute), 902, 903, 890, 895), signal.Short},
		{"already over", minute(at, 1055, 1060, 1052, 1058), minute(at.Add(time.Minute), 1058, 1065, 1055, 1062), signal.None},
		{"only a wick over", minute(at, 1040, 1048, 1035, 1045), minute(at.Add(time.Minute), 1045, 1060, 1040, 1048), signal.None},
	}
	for _, c := range cases {
		if got := levelVote(signal.LevelBreak, lv, c.before, c.last); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if got := levelVote(signal.LevelBreak, signal.Levels{}, minute(at, 1040, 1048, 1035, 1045), minute(at.Add(time.Minute), 1045, 1060, 1044, 1055)); got != signal.None {
		t.Errorf("no levels: %s", got)
	}
}

func TestALevelTouchedAndLeftByTheCloseOfTheLastBarPointsBackFromIt(t *testing.T) {
	lv := signal.Levels{FirstHigh: 1050, FirstLow: 950, PrevHigh: 1100, PrevLow: 900}
	at := nine.Add(time.Hour)
	cases := []struct {
		name         string
		before, last market.Bar
		want         signal.Direction
	}{
		{"back under the high of yesterday", minute(at, 1085, 1095, 1080, 1090), minute(at.Add(time.Minute), 1090, 1104, 1085, 1088), signal.Short},
		{"back over the first low", minute(at, 960, 965, 955, 958), minute(at.Add(time.Minute), 958, 960, 946, 955), signal.Long},
		{"closed past the level", minute(at, 1085, 1095, 1080, 1090), minute(at.Add(time.Minute), 1090, 1110, 1088, 1105), signal.None},
		{"did not reach it", minute(at, 1085, 1095, 1080, 1090), minute(at.Add(time.Minute), 1090, 1098, 1085, 1088), signal.None},
	}
	for _, c := range cases {
		if got := levelVote(signal.LevelReject, lv, c.before, c.last); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestAnUpBarBuysAndADownBarSells(t *testing.T) {
	at := nine.Add(time.Hour)
	before := minute(at, 1000, 1020, 990, 1010)
	next := at.Add(time.Minute)
	cases := []struct {
		name  string
		check signal.Check
		last  market.Bar
		want  signal.Direction
	}{
		{"a higher high and a higher low", signal.UpBar, minute(next, 1010, 1030, 1000, 1005), signal.Long},
		{"a lower high and a lower low", signal.UpBar, minute(next, 1000, 1015, 980, 1012), signal.Short},
		{"inside", signal.UpBar, minute(next, 1005, 1015, 995, 1012), signal.None},
		{"outside", signal.UpBar, minute(next, 1005, 1025, 985, 1020), signal.None},
		{"a close over the close before and the open", signal.UpBarClose, minute(next, 1005, 1015, 995, 1012), signal.Long},
		{"a close under the close before and the open", signal.UpBarClose, minute(next, 1009, 1015, 995, 1000), signal.Short},
		{"a close over the close before under the open", signal.UpBarClose, minute(next, 1015, 1018, 995, 1012), signal.None},
	}
	for _, c := range cases {
		if got := levelVote(c.check, signal.Levels{}, before, c.last); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
