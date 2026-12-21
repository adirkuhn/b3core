package chart

import "math"

// Candle is a pattern of one to three sessions.
type Candle string

// The patterns that are recognised.
const (
	NoCandle           Candle = ""
	Doji               Candle = "doji"
	Hammer             Candle = "hammer"
	InvertedHammer     Candle = "inverted_hammer"
	HangingMan         Candle = "hanging_man"
	ShootingStar       Candle = "shooting_star"
	BullishMarubozu    Candle = "bullish_marubozu"
	BearishMarubozu    Candle = "bearish_marubozu"
	BullishEngulfing   Candle = "bullish_engulfing"
	BearishEngulfing   Candle = "bearish_engulfing"
	BullishHarami      Candle = "bullish_harami"
	BearishHarami      Candle = "bearish_harami"
	PiercingLine       Candle = "piercing_line"
	DarkCloudCover     Candle = "dark_cloud_cover"
	MorningStar        Candle = "morning_star"
	EveningStar        Candle = "evening_star"
	ThreeWhiteSoldiers Candle = "three_white_soldiers"
	ThreeBlackCrows    Candle = "three_black_crows"
)

// Bias is the direction that a pattern hints at. A doji hints at none.
func (c Candle) Bias() Direction {
	switch c {
	case Hammer, InvertedHammer, BullishEngulfing, BullishHarami, PiercingLine, MorningStar, ThreeWhiteSoldiers, BullishMarubozu:
		return Bullish
	case HangingMan, ShootingStar, BearishEngulfing, BearishHarami, DarkCloudCover, EveningStar, ThreeBlackCrows, BearishMarubozu:
		return Bearish
	default:
		return ""
	}
}

func (c Candle) isBullish() bool { return c.Bias() == Bullish }
func (c Candle) isBearish() bool { return c.Bias() == Bearish }

const (
	// bodyBars is how many sessions give the ordinary size of a body.
	bodyBars = 10
	// longBody is how much bigger than ordinary a long body is.
	longBody = 1.5
	// moveBars is how far back the move before a pattern is measured.
	moveBars = 5
	// dojiBody and marubozuBody are shares of the range of the session.
	dojiBody     = 0.1
	marubozuBody = 0.95
)

// candle is one session seen as a candle.
type candle struct {
	Bar
	body, top, bottom, upper, lower, span float64
	long                                  bool
}

func (c candle) rose() bool           { return c.Close > c.Open }
func (c candle) fell() bool           { return c.Close < c.Open }
func (c candle) mid() float64         { return (c.Open + c.Close) / 2 }
func (c candle) holds(p float64) bool { return p >= c.bottom && p <= c.top }

func candleAt(bars []Bar, i int) candle {
	b := bars[i]
	c := candle{Bar: b, body: math.Abs(b.Close - b.Open), top: max(b.Open, b.Close), bottom: min(b.Open, b.Close)}
	c.upper, c.lower, c.span = b.High-c.top, c.bottom-b.Low, b.High-b.Low
	var sum float64
	from := max(0, i-bodyBars)
	for _, p := range bars[from:i] {
		sum += math.Abs(p.Close - p.Open)
	}
	if i > from {
		c.long = c.body > longBody*sum/float64(i-from)
	}
	return c
}

// moveBefore is 1 when the price rose in the sessions before index start, -1
// when it fell and 0 when it did not move or the history is too short.
func moveBefore(bars []Bar, start int) int {
	if start < moveBars+1 {
		return 0
	}
	return sign(bars[start-1].Close - bars[start-1-moveBars].Close)
}

// CandleAt names the pattern that ends on session i. The patterns of three
// sessions come first, then those of two and then those of one. A reversal
// pattern counts only after a move in the other direction.
func CandleAt(bars []Bar, i int) Candle {
	if i < 1 || bars[i].High == bars[i].Low {
		return NoCandle
	}
	if i >= 2 {
		if c := threeSessions(candleAt(bars, i-2), candleAt(bars, i-1), candleAt(bars, i), moveBefore(bars, i-2)); c != NoCandle {
			return c
		}
	}
	if c := twoSessions(candleAt(bars, i-1), candleAt(bars, i), moveBefore(bars, i-1)); c != NoCandle {
		return c
	}
	return oneSession(candleAt(bars, i), moveBefore(bars, i))
}

func threeSessions(a, b, c candle, move int) Candle {
	small := b.body <= a.body/2
	switch {
	case move < 0 && a.fell() && a.long && small && b.top <= a.Close && c.rose() && c.Close > a.mid():
		return MorningStar
	case move > 0 && a.rose() && a.long && small && b.bottom >= a.Close && c.fell() && c.Close < a.mid():
		return EveningStar
	}
	soldier := func(x candle) bool { return x.rose() && x.long && x.upper <= x.body/4 }
	crow := func(x candle) bool { return x.fell() && x.long && x.lower <= x.body/4 }
	switch {
	case soldier(a) && soldier(b) && soldier(c) && b.Close > a.Close && c.Close > b.Close && a.holds(b.Open) && b.holds(c.Open):
		return ThreeWhiteSoldiers
	case crow(a) && crow(b) && crow(c) && b.Close < a.Close && c.Close < b.Close && a.holds(b.Open) && b.holds(c.Open):
		return ThreeBlackCrows
	}
	return NoCandle
}

func twoSessions(a, b candle, move int) Candle {
	engulfs := b.top >= a.top && b.bottom <= a.bottom
	inside := b.top <= a.top && b.bottom >= a.bottom && b.body <= a.body/2
	switch {
	case move < 0 && engulfs && a.fell() && b.rose():
		return BullishEngulfing
	case move > 0 && engulfs && a.rose() && b.fell():
		return BearishEngulfing
	case move < 0 && a.fell() && a.long && b.rose() && b.Open < a.Close && b.Close > a.mid() && b.Close < a.Open:
		return PiercingLine
	case move > 0 && a.rose() && a.long && b.fell() && b.Open > a.Close && b.Close < a.mid() && b.Close > a.Open:
		return DarkCloudCover
	case move < 0 && a.fell() && a.long && inside:
		return BullishHarami
	case move > 0 && a.rose() && a.long && inside:
		return BearishHarami
	}
	return NoCandle
}

func oneSession(c candle, move int) Candle {
	hammer := c.body > 0 && c.lower >= 2*c.body && c.upper <= c.body/2
	inverted := c.body > 0 && c.upper >= 2*c.body && c.lower <= c.body/2
	switch {
	case c.long && c.body >= marubozuBody*c.span && c.rose():
		return BullishMarubozu
	case c.long && c.body >= marubozuBody*c.span && c.fell():
		return BearishMarubozu
	case hammer && move < 0:
		return Hammer
	case hammer && move > 0:
		return HangingMan
	case inverted && move < 0:
		return InvertedHammer
	case inverted && move > 0:
		return ShootingStar
	case c.body <= dojiBody*c.span:
		return Doji
	}
	return NoCandle
}
