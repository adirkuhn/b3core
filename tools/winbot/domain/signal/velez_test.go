package signal_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// velezVote reads the sign velez of the minute bars given with the rule.
func velezVote(t *testing.T, rule signal.VelezRule, bars []market.Bar) signal.Direction {
	t.Helper()
	in := signal.Input{Bars: map[market.Timeframe][]market.Bar{market.M1: bars}, Velez: rule}
	got := signal.Assess(in, signal.Rules{Frames: map[market.Timeframe][]signal.Check{market.M1: {signal.Velez}}})
	return got.Frames[0].Votes[0].Direction
}

// after is the bars with one more minute bar after the last.
func after(bars []market.Bar, open, high, low, close market.Points) []market.Bar {
	at := bars[len(bars)-1].Start.Add(time.Minute)
	return append(append([]market.Bar(nil), bars...), minute(at, open, high, low, close))
}

// falling is a calm flat stretch and then a fast fall, far from the SMA 20
// with the SMA 20 far from the SMA 200: a hockey stick down.
func falling() []market.Bar {
	bars := calm(200, 1000, nine)
	price := market.Points(1000)
	for range 20 {
		bars = after(bars, price, price+5, price-20, price-15)
		price -= 15
	}
	return bars
}

func TestVelezBuysTheElephantOutOfTheSqueeze(t *testing.T) {
	bars := after(calm(220, 1000, nine), 1000, 1032, 998, 1030)
	if got := velezVote(t, signal.VelezRule{Position: 1}, bars); got != signal.Long {
		t.Errorf("elephant out of the squeeze = %s, want long", got)
	}
}

func TestVelezSellsTheBearElephantOutOfTheSqueeze(t *testing.T) {
	bars := after(calm(220, 1000, nine), 1000, 1002, 968, 970)
	if got := velezVote(t, signal.VelezRule{Position: 1}, bars); got != signal.Short {
		t.Errorf("bear elephant out of the squeeze = %s, want short", got)
	}
}

func TestVelezBuysTheColourChangeOutOfTheSqueeze(t *testing.T) {
	bars := after(calm(219, 1000, nine), 1003, 1004, 996, 997)
	bars = after(bars, 997, 1009, 996, 1008)
	if got := velezVote(t, signal.VelezRule{Position: 1}, bars); got != signal.Long {
		t.Errorf("green closing over the red open = %s, want long", got)
	}
}

func TestVelezLeavesAPlainBarOfTheSqueeze(t *testing.T) {
	bars := after(calm(220, 1000, nine), 1000, 1006, 998, 1004)
	if got := velezVote(t, signal.VelezRule{Position: 1}, bars); got != signal.None {
		t.Errorf("a plain bar = %s, want none", got)
	}
}

func TestVelezLeavesAnElephantAfterARun(t *testing.T) {
	var bars []market.Bar
	price := market.Points(1000)
	for i := range 220 {
		bars = append(bars, minute(nine.Add(time.Duration(i)*time.Minute), price, price+6, price-4, price+1))
		price++
	}
	bars = after(bars, price, price+32, price-2, price+30)
	if got := velezVote(t, signal.VelezRule{}, bars); got != signal.None {
		t.Errorf("an elephant far from any squeeze = %s, want none", got)
	}
}

func TestVelezBuysTheTailOfTheHockeyStick(t *testing.T) {
	bars := after(falling(), 700, 705, 650, 702)
	if got := velezVote(t, signal.VelezRule{Position: 3}, bars); got != signal.Long {
		t.Errorf("tail under the hockey stick = %s, want long", got)
	}
	if got := velezVote(t, signal.VelezRule{Position: 1}, bars); got != signal.None {
		t.Errorf("position 1 only = %s, want none", got)
	}
	if got := velezVote(t, signal.VelezRule{}, bars); got != signal.Long {
		t.Errorf("both positions = %s, want long", got)
	}
}

func TestVelezLeavesTheFallWithoutATurn(t *testing.T) {
	bars := after(falling(), 700, 705, 680, 685)
	if got := velezVote(t, signal.VelezRule{Position: 3}, bars); got != signal.None {
		t.Errorf("one more red bar = %s, want none", got)
	}
}
