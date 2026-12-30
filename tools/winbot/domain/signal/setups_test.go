package signal_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/indicator"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// vote reads one sign of the minute bars, with the session given.
func vote(check signal.Check, bars, session []market.Bar) signal.Direction {
	in := signal.Input{Bars: map[market.Timeframe][]market.Bar{market.M1: bars}, Session: session}
	got := signal.Assess(in, signal.Rules{Frames: map[market.Timeframe][]signal.Check{market.M1: {check}}})
	if len(got.Frames) == 0 || len(got.Frames[0].Votes) == 0 {
		return signal.None
	}
	return got.Frames[0].Votes[0].Direction
}

func moves(parts ...[]market.Points) []market.Points {
	var out []market.Points
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// zigzag is n moves of size up then down in turn.
func zigzag(n int, size market.Points) []market.Points {
	out := make([]market.Points, n)
	for i := range out {
		out[i] = size
		if i%2 == 1 {
			out[i] = -size
		}
	}
	return out
}

func TestTheCrossOfTheAveragesPointsTheWayForAFewBars(t *testing.T) {
	bars := legs(moves(repeat(40, -10), repeat(20, 30))...)
	fast, slow := indicator.EMA(indicator.Closes(bars), 9), indicator.EMA(indicator.Closes(bars), 21)
	cross := 0
	for i := 41; i < len(bars); i++ {
		if fast[i] > slow[i] && fast[i-1] <= slow[i-1] {
			cross = i
			break
		}
	}
	if cross == 0 {
		t.Fatal("no cross in the bars")
	}
	if got := vote(signal.Cross, bars[:cross+1], nil); got != signal.Long {
		t.Errorf("on the cross: %s", got)
	}
	if got := vote(signal.Cross, bars[:cross+3], nil); got != signal.Long {
		t.Errorf("two bars after the cross: %s", got)
	}
	if got := vote(signal.Cross, bars[:cross+6], nil); got != signal.None {
		t.Errorf("five bars after the cross: %s", got)
	}
	if got := vote(signal.Cross, bars[:cross], nil); got != signal.None {
		t.Errorf("before the cross: %s", got)
	}
}

func TestLarryWilliams91BuysTheBreakOfTheBarTheEMA9TurnedUpOn(t *testing.T) {
	bars := legs(moves(repeat(40, -10), []market.Points{30, 40, 40})...)
	ema := indicator.EMA(indicator.Closes(bars), 9)
	turn := 0
	for i := 41; i < len(bars); i++ {
		if ema[i] > ema[i-1] && ema[i-1] <= ema[i-2] {
			turn = i
			break
		}
	}
	if turn == 0 || turn+1 >= len(bars) {
		t.Fatalf("turn at %d of %d", turn, len(bars))
	}
	if bars[turn+1].Close <= bars[turn].High {
		t.Fatal("the bar after the turn does not break its high")
	}
	if got := vote(signal.Larry91, bars[:turn+2], nil); got != signal.Long {
		t.Errorf("on the break: %s", got)
	}
	if got := vote(signal.Larry91, bars[:turn+1], nil); got != signal.None {
		t.Errorf("on the bar of the turn: %s", got)
	}
	down := legs(moves(repeat(40, 10), []market.Points{-30, -40, -40})...)
	if got := vote(signal.Larry91, down, nil); got != signal.Short {
		t.Errorf("the mirror: %s", got)
	}
	if got := vote(signal.Larry91, legs(repeat(45, 10)...), nil); got != signal.None {
		t.Errorf("a straight run: %s", got)
	}
}

func TestTheOpeningRangeBreaks(t *testing.T) {
	session := legs(zigzag(30, 40)...) // 30 minutes between 129995 and 130045
	after := func(close market.Points) []market.Bar {
		bars := append(legs(zigzag(40, 10)...), market.Bar{Start: session[0].Start.Add(45 * time.Minute), Open: close, High: close + 5, Low: close - 5, Close: close})
		return bars
	}
	full := append(append([]market.Bar(nil), session...), market.Bar{Start: session[0].Start.Add(45 * time.Minute)})
	if got := vote(signal.OpeningRange, after(130100), full); got != signal.Long {
		t.Errorf("over the range: %s", got)
	}
	if got := vote(signal.OpeningRange, after(129900), full); got != signal.Short {
		t.Errorf("under the range: %s", got)
	}
	if got := vote(signal.OpeningRange, after(130020), full); got != signal.None {
		t.Errorf("inside the range: %s", got)
	}
	if got := vote(signal.OpeningRange, after(130100), session[:20]); got != signal.None {
		t.Errorf("before the range closed: %s", got)
	}
}

func TestBollingerClosedOutsideThenInside(t *testing.T) {
	flat := zigzag(40, 30)
	if got := vote(signal.Bollinger, legs(moves(flat, []market.Points{-70, 50})...), nil); got != signal.Long {
		t.Errorf("back inside from under: %s", got)
	}
	if got := vote(signal.Bollinger, legs(moves(flat, []market.Points{70, -50})...), nil); got != signal.Short {
		t.Errorf("back inside from over: %s", got)
	}
	if got := vote(signal.Bollinger, legs(moves(flat, []market.Points{-70, 5})...), nil); got != signal.None {
		t.Errorf("a weak bar: %s", got)
	}
	if got := vote(signal.Bollinger, legs(flat...), nil); got != signal.None {
		t.Errorf("never outside: %s", got)
	}
}

func TestTheDonchianChannelBreaks(t *testing.T) {
	flat := zigzag(40, 10)
	if got := vote(signal.Donchian, legs(moves(flat, []market.Points{60})...), nil); got != signal.Long {
		t.Errorf("over 20 bars: %s", got)
	}
	if got := vote(signal.Donchian, legs(moves(flat, []market.Points{-60})...), nil); got != signal.Short {
		t.Errorf("under 20 bars: %s", got)
	}
	if got := vote(signal.Donchian, legs(flat...), nil); got != signal.None {
		t.Errorf("inside: %s", got)
	}
}

func TestConnorsRSI2BuysADipInARise(t *testing.T) {
	if got := vote(signal.RSI2, legs(moves(repeat(60, 10), []market.Points{-40, -40})...), nil); got != signal.Long {
		t.Errorf("a dip in a rise: %s", got)
	}
	if got := vote(signal.RSI2, legs(moves(repeat(60, -10), []market.Points{40, 40})...), nil); got != signal.Short {
		t.Errorf("a bounce in a fall: %s", got)
	}
	if got := vote(signal.RSI2, legs(moves(repeat(60, -10), []market.Points{-40, -40})...), nil); got != signal.None {
		t.Errorf("a dip in a fall: %s", got)
	}
}

func TestATouchOfTheVWAPInATrendTurnsBack(t *testing.T) {
	session := []market.Bar{{High: 130010, Low: 129990, Close: 130000, Volume: 1_000_000}}
	bars := legs(moves(repeat(37, 0), []market.Points{0, 30})...) // around 130000, then a bar up
	if got := vote(signal.VWAPTouch, bars, session); got != signal.Long {
		t.Errorf("up off the VWAP: %s", got)
	}
	high := []market.Bar{{High: 129810, Low: 129790, Close: 129800, Volume: 1_000_000}}
	if got := vote(signal.VWAPTouch, bars, high); got != signal.None {
		t.Errorf("far over the VWAP: %s", got)
	}
}

// The early break of the RSI: a line of falling highs of the RSI broken up
// while the price is under the high of the stretch.
func TestTheRSIBreaksItsLineBeforeThePrice(t *testing.T) {
	// A range, a strong rise, a fall, a weaker rise, a fall, and a rise.
	bars := legs(moves(alt(30, 20, -20), alt(8, 50, -10), alt(10, -25, 5), alt(6, 35, -10), alt(8, -25, 5), alt(8, 50, 50))...)
	top := market.Points(0)
	for _, b := range bars[:38] {
		top = max(top, b.High)
	}
	found := false
	for end := 40; end <= len(bars); end++ {
		got := vote(signal.RSIBreak, bars[:end], nil)
		if got == signal.Short {
			t.Errorf("a sell at bar %d", end)
		}
		if got == signal.Long {
			found = true
			if bars[end-1].Close >= top {
				t.Errorf("the break at bar %d came after the price %d passed the top %d", end, bars[end-1].Close, top)
			}
		}
	}
	if !found {
		t.Error("no early break")
	}
	for end := 36; end <= 60; end++ {
		if got := vote(signal.RSIBreak, legs(repeat(end, 10)...), nil); got != signal.None {
			t.Errorf("a straight rise of %d bars: %s", end, got)
		}
	}
}

// alt is n moves of a and b in turn.
func alt(n int, a, b market.Points) []market.Points {
	out := make([]market.Points, n)
	for i := range out {
		out[i] = a
		if i%2 == 1 {
			out[i] = b
		}
	}
	return out
}
