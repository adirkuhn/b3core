package signal_test

import (
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// legs builds minute bars from a start price, one bar a move, with a wick of
// 5 points on the side each bar closed.
func legs(moves ...market.Points) []market.Bar {
	out := make([]market.Bar, len(moves))
	price := market.Points(130000)
	for i, m := range moves {
		open := price
		price += m
		b := market.Bar{Start: t0.Add(time.Duration(i) * time.Minute), Frame: market.M1, Open: open, Close: price, Volume: 100}
		b.High, b.Low = max(open, price)+5, min(open, price)-5
		out[i] = b
	}
	return out
}

func repeat(n int, m market.Points) []market.Points {
	out := make([]market.Points, n)
	for i := range out {
		out[i] = m
	}
	return out
}

func readPullback(bars []market.Bar) signal.Vote {
	in := signal.Input{Bars: map[market.Timeframe][]market.Bar{market.M1: bars}, Session: bars}
	got := signal.Assess(in, signal.Rules{Frames: map[market.Timeframe][]signal.Check{market.M1: {signal.Pullback}}})
	return got.Frames[0].Votes[0]
}

func TestAPullbackToTheEMA21ThatTurnsBackIsAnEntry(t *testing.T) {
	up := legs(append(append(repeat(50, 20), repeat(5, -60)...), 80)...)
	if v := readPullback(up); v.Direction != signal.Long {
		t.Errorf("long pullback = %+v", v)
	}
	down := legs(append(append(repeat(50, -20), repeat(5, 60)...), -80)...)
	if v := readPullback(down); v.Direction != signal.Short {
		t.Errorf("short pullback = %+v", v)
	}
}

func TestARunWithoutAPullbackIsNoEntry(t *testing.T) {
	if v := readPullback(legs(repeat(56, 20)...)); v.Direction != signal.None || !strings.Contains(v.Detail, "EMA21") {
		t.Errorf("run = %+v", v)
	}
	// It came back to the EMA21 but has not turned yet.
	if v := readPullback(legs(append(repeat(50, 20), repeat(6, -60)...)...)); v.Direction != signal.None {
		t.Errorf("still falling = %+v", v)
	}
}

func TestAPriceFarFromTheVWAPOrAnRSIAtItsLimitIsStretched(t *testing.T) {
	in := allFrames(30)
	limits := signal.Stretch{MaxVWAPATR: 1}
	in.Session = in.Bars[market.M1][len(in.Bars[market.M1])-1:]
	if stretched, why := limits.Stretched(in, signal.Long); stretched {
		t.Fatalf("at the VWAP: stretched, %s", why)
	}
	// The VWAP of a session that traded far below the price.
	in.Session = []market.Bar{{High: 120100, Low: 119900, Close: 120000, Volume: 1000}}
	if stretched, why := limits.Stretched(in, signal.Long); !stretched || !strings.Contains(why, "VWAP") {
		t.Errorf("far over the VWAP: %v, %s", stretched, why)
	}
	if stretched, _ := limits.Stretched(in, signal.Short); stretched {
		t.Error("a short is not stretched by a price over the VWAP")
	}
	in.Session = in.Bars[market.M1][len(in.Bars[market.M1])-1:]
	in.Bars[market.M1] = legs(repeat(40, 20)...)
	if stretched, why := (signal.Stretch{RSILimit: 70}).Stretched(in, signal.Long); !stretched || !strings.Contains(why, "RSI") {
		t.Errorf("RSI of a straight run: %v, %s", stretched, why)
	}
	if stretched, _ := (signal.Stretch{}).Stretched(in, signal.Long); stretched {
		t.Error("no limits: stretched")
	}
}
