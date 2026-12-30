package signal_test

import (
	"reflect"
	"testing"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// A reader keeps the reading of a frame until its next bar, a minute bar of
// the session or a level changes: it tells what a fresh reading tells.
func TestAReaderTellsWhatAFreshReadingTells(t *testing.T) {
	rules := signal.Rules{Frames: map[market.Timeframe][]signal.Check{
		market.M5: {signal.Trend, signal.Momentum, signal.VWAP, signal.LevelBreak},
		market.M1: {signal.Trend, signal.VWAP, signal.Volume},
	}}
	m1 := legs(moves(repeat(60, 10), repeat(40, -12), repeat(60, 8))...)
	var m5 []market.Bar
	for i := 0; i+5 <= len(m1); i += 5 {
		b := m1[i]
		b.Frame, b.Close = market.M5, m1[i+4].Close
		for _, x := range m1[i : i+5] {
			b.High, b.Low = max(b.High, x.High), min(b.Low, x.Low)
		}
		m5 = append(m5, b)
	}
	reader := signal.NewReader()
	// Two readers of the same day share what each sign told.
	shared := signal.NewSigns()
	first, second := signal.NewSharedReader(shared), signal.NewSharedReader(shared)
	for n := 40; n <= len(m1); n++ {
		fives := m5[:n/5]
		session := m1[max(0, n-30):n]
		lv := signal.Levels{PrevHigh: m1[n-1].Close + 40, PrevLow: m1[n-1].Close - 40}
		if n%7 == 0 {
			lv.FirstHigh = m1[n-1].Close - 5 // a level that moves under the price
		}
		for range 3 { // the trigger checks many times a bar
			in := signal.Input{Bars: map[market.Timeframe][]market.Bar{market.M1: m1[:n], market.M5: fives}, Session: session, Levels: lv}
			if got, want := reader.Assess(in, rules), signal.Assess(in, rules); !reflect.DeepEqual(got, want) {
				t.Fatalf("bar %d: reader %+v, fresh %+v", n, got, want)
			}
			if got, want := first.Assess(in, rules), signal.Assess(in, rules); !reflect.DeepEqual(got, want) {
				t.Fatalf("bar %d: first shared reader %+v, fresh %+v", n, got, want)
			}
			other := signal.Rules{Frames: map[market.Timeframe][]signal.Check{market.M5: {signal.Trend, signal.Structure}}}
			if got, want := second.Assess(in, other), signal.Assess(in, other); !reflect.DeepEqual(got, want) {
				t.Fatalf("bar %d: second shared reader %+v, fresh %+v", n, got, want)
			}
		}
	}
	// New rules are read afresh.
	in := signal.Input{Bars: map[market.Timeframe][]market.Bar{market.M1: m1, market.M5: m5}, Session: m1[len(m1)-30:]}
	other := signal.Rules{Frames: map[market.Timeframe][]signal.Check{market.M5: {signal.Structure}}}
	if got, want := reader.Assess(in, other), signal.Assess(in, other); !reflect.DeepEqual(got, want) {
		t.Errorf("new rules: reader %+v, fresh %+v", got, want)
	}
}
