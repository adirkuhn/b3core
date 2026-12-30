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

// box is bars of a frame between 129800 and 130200, each 200 points high.
func box(frame market.Timeframe, n int) []market.Bar {
	out := make([]market.Bar, n)
	for i := range out {
		low := market.Points(129800 + 200*(i%3)/2)
		out[i] = market.Bar{Start: t0.Add(time.Duration(i) * frame.Duration()), Frame: frame, Open: low + 50, High: low + 200, Low: low, Close: low + 150, Volume: 100}
	}
	return out
}

func TestABuyNearTheTopOrASellNearTheBottomIsSkipped(t *testing.T) {
	m5 := box(market.M5, 30) // the top is 130200, the bottom 129800, the ATR 200 or so
	at := func(price market.Points) signal.Input {
		m1 := []market.Bar{{Start: t0, Frame: market.M1, Open: price, High: price, Low: price, Close: price, Volume: 1}}
		return signal.Input{Bars: map[market.Timeframe][]market.Bar{market.M1: m1, market.M5: m5}, Session: m5}
	}
	edge := signal.Stretch{EdgeATR: 0.5}
	if stretched, why := edge.Stretched(at(130150), signal.Long); !stretched || !strings.Contains(why, "top") {
		t.Errorf("a buy 50 points under the top: %v, %s", stretched, why)
	}
	if stretched, why := edge.Stretched(at(130150), signal.Short); stretched {
		t.Errorf("a sell far from the bottom: %s", why)
	}
	if stretched, why := edge.Stretched(at(129850), signal.Short); !stretched || !strings.Contains(why, "bottom") {
		t.Errorf("a sell 50 points over the bottom: %v, %s", stretched, why)
	}
	if stretched, _ := edge.Stretched(at(129950), signal.Long); stretched {
		t.Error("a buy far from the top was skipped")
	}
	// Over the top of the last bars only: a new high of the day is the top.
	recent := signal.Stretch{EdgeATR: 0.5, EdgeBars: 3}
	in := at(130150)
	in.Session = append([]market.Bar{{High: 131000, Low: 129000}}, m5...)
	if stretched, _ := recent.Stretched(in, signal.Long); !stretched {
		t.Error("a buy under the top of the last bars was taken")
	}
	if stretched, _ := edge.Stretched(in, signal.Long); stretched {
		t.Error("a buy far under the top of the day was skipped")
	}
}
