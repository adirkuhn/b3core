package chart

import (
	"testing"
)

func TestAHighThatClosesBackBelowIsAFalseBreakout(t *testing.T) {
	bars, _ := flat(70, 50)
	// The highest high of the stretch is 101. Session 65 trades up to 104 and
	// closes at 102, above it; session 66 closes back at 100.
	bars[65].High, bars[65].Close, bars[65].Low = 104, 102, 100.5
	bars[66].High, bars[66].Close, bars[66].Low = 102, 100, 99.5
	// Session 68 closes below the low of the stretch, 99.5: confirmed.
	bars[68].Close = 99
	found := FalseBreakouts(bars)
	if len(found) != 1 {
		t.Fatalf("FalseBreakouts() = %+v, want one", found)
	}
	s := found[0]
	if s.Name != FalseBreakout || s.Direction != Bearish || !s.Date.Equal(bars[66].Date) || s.Level == nil || *s.Level != 99.5 ||
		s.Status != SetupConfirmed || !s.ConfirmedOn.Equal(bars[68].Date) || s.Breakout() {
		t.Errorf("got %+v", s)
	}
}

func TestAWickThroughTheLowIsABullishFalseBreakout(t *testing.T) {
	bars, _ := flat(70, 50)
	bars[69].Low, bars[69].Close, bars[69].High = 96, 100.2, 100.8
	found := FalseBreakouts(bars)
	if len(found) != 1 || found[0].Direction != Bullish || *found[0].Level != 100.8 || found[0].Status != SetupPending {
		t.Fatalf("FalseBreakouts() = %+v", found)
	}
}

func TestAHighThatHoldsIsNoFalseBreakout(t *testing.T) {
	bars, _ := flat(70, 50)
	for i := 64; i < 70; i++ {
		bars[i].High, bars[i].Close, bars[i].Low = 104+float64(i-64), 103+float64(i-64), 102+float64(i-64)
	}
	if found := FalseBreakouts(bars); len(found) != 0 {
		t.Errorf("FalseBreakouts() = %+v, want none", found)
	}
}

func TestAFalseBreakoutTooLateIsNone(t *testing.T) {
	bars, _ := flat(70, 50)
	// Three closes above, then back: the breakout held too long to be false.
	for i := 62; i < 65; i++ {
		bars[i].High, bars[i].Close = 104, 103
	}
	bars[65].Close = 100
	if found := FalseBreakouts(bars); len(found) != 0 {
		t.Errorf("FalseBreakouts() = %+v, want none", found)
	}
}

func TestTooFewSessionsHaveNoFalseBreakout(t *testing.T) {
	bars, _ := flat(falseBreakoutLookback, 50)
	bars[len(bars)-1].High = 110
	if found := FalseBreakouts(bars); len(found) != 0 {
		t.Errorf("FalseBreakouts() = %+v", found)
	}
}

func TestSetupsIncludeTheFalseBreakouts(t *testing.T) {
	bars, _ := flat(70, 50)
	bars[69].Low, bars[69].Close, bars[69].High = 96, 100.2, 100.8
	if found := only(Setups(bars), FalseBreakout); len(found) != 1 {
		t.Errorf("Setups() lacks the false breakout: %+v", Setups(bars))
	}
}
