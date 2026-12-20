package chart

import "math"

// Candle is a pattern that hints at a reversal.
type Candle string

// The patterns that are recognised.
const (
	NoCandle         Candle = ""
	Hammer           Candle = "hammer"
	BullishEngulfing Candle = "bullish_engulfing"
	ShootingStar     Candle = "shooting_star"
	BearishEngulfing Candle = "bearish_engulfing"
)

func (c Candle) isBullish() bool { return c == Hammer || c == BullishEngulfing }
func (c Candle) isBearish() bool { return c == ShootingStar || c == BearishEngulfing }

// CandleOf names the pattern that the last bar forms with the previous one.
func CandleOf(previous, last Bar) Candle {
	body := math.Abs(last.Close - last.Open)
	if body == 0 {
		return NoCandle
	}
	top, bottom := max(last.Open, last.Close), min(last.Open, last.Close)
	upper, lower := last.High-top, bottom-last.Low
	engulfs := top >= max(previous.Open, previous.Close) && bottom <= min(previous.Open, previous.Close)
	rose, hadRisen := last.Close > last.Open, previous.Close > previous.Open
	hadFallen := previous.Close < previous.Open
	switch {
	case engulfs && rose && hadFallen:
		return BullishEngulfing
	case engulfs && !rose && hadRisen:
		return BearishEngulfing
	case lower >= 2*body && upper <= body/2:
		return Hammer
	case upper >= 2*body && lower <= body/2:
		return ShootingStar
	default:
		return NoCandle
	}
}
