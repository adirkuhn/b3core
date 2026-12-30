package signal_test

import (
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

var t0 = time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)

// trend builds bars that move step points three bars, then pull back two
// thirds of it two bars, so that momentum and swings are well defined. Bars
// have a wick only on the side they closed.
func trend(frame market.Timeframe, n int, step market.Points) []market.Bar {
	out := make([]market.Bar, n)
	price := market.Points(130000)
	for i := range n {
		move := step
		if i%5 >= 3 {
			move = -step * 2 / 3
		}
		open := price
		price += move
		b := market.Bar{Start: t0.Add(time.Duration(i) * frame.Duration()), Frame: frame, Open: open, Close: price, Volume: 100}
		if price > open {
			b.High, b.Low = price+5, open
		} else {
			b.High, b.Low = open, price-5
		}
		out[i] = b
	}
	out[n-1].Volume = 200 // the last bar is traded above the average
	return out
}

func allFrames(step market.Points) signal.Input {
	in := signal.Input{Bars: map[market.Timeframe][]market.Bar{}}
	for _, f := range market.Frames {
		in.Bars[f] = trend(f, 118, step)
	}
	in.Session = in.Bars[market.M1]
	return in
}

func TestAssessAllAgreeLong(t *testing.T) {
	got := signal.Assess(allFrames(30), signal.DefaultRules())
	if got.Direction != signal.Long || !got.Agree || got.Score != 100 {
		t.Fatalf("Assess() = %+v, want an agreed long of 100", got)
	}
	if len(got.Frames) != len(signal.DefaultRules().Frames) {
		t.Errorf("frames = %d, want %d", len(got.Frames), len(signal.DefaultRules().Frames))
	}
}

func TestAssessAllAgreeShort(t *testing.T) {
	got := signal.Assess(allFrames(-30), signal.DefaultRules())
	if got.Direction != signal.Short || !got.Agree {
		t.Fatalf("Assess() = %+v, want an agreed short", got)
	}
}

func TestOneFrameAgainstBlocks(t *testing.T) {
	in := allFrames(30)
	in.Bars[market.M15] = trend(market.M15, 118, -30)
	got := signal.Assess(in, signal.DefaultRules())
	if got.Agree {
		t.Fatalf("Assess() = %+v, want no agreement", got)
	}
	if got.Direction != signal.Long || got.Score >= 100 || got.Score < 50 {
		t.Errorf("Assess() = %+v, want a long majority under 100", got)
	}
	if !strings.Contains(strings.Join(got.Against(), " "), "15m") {
		t.Errorf("Against() = %v, want the 15m named", got.Against())
	}
}

func TestShortHistoryBlocks(t *testing.T) {
	in := allFrames(30)
	in.Bars[market.H1] = in.Bars[market.H1][:10]
	got := signal.Assess(in, signal.DefaultRules())
	if got.Agree || got.Ready {
		t.Fatalf("Assess() = %+v, want not ready", got)
	}
}

func TestQuietVolumeBlocks(t *testing.T) {
	in := allFrames(30)
	m1 := in.Bars[market.M1]
	m1[len(m1)-1].Volume = 10
	got := signal.Assess(in, signal.DefaultRules())
	if got.Agree {
		t.Fatalf("Assess() = %+v, want the quiet bar to block", got)
	}
}

func TestPriceUnderVWAPBlocksLong(t *testing.T) {
	in := allFrames(30)
	// A session that traded far above the price.
	in.Session = []market.Bar{{High: 200000, Low: 199000, Close: 199500, Volume: 1000}}
	got := signal.Assess(in, signal.DefaultRules())
	if got.Agree {
		t.Fatalf("Assess() = %+v, want the VWAP to block", got)
	}
}
