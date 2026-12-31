// Package signal reads the technical signs of every frame and tells whether
// they all point the same way.
package signal

import (
	"fmt"
	"math"

	"github.com/adirkuhn/b3core/tools/winbot/domain/indicator"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// Direction of a trade or of a sign.
type Direction int

// The directions. None means a sign points nowhere, which counts as against.
const (
	Short Direction = -1
	None  Direction = 0
	Long  Direction = 1
)

func (d Direction) String() string {
	switch d {
	case Long:
		return "long"
	case Short:
		return "short"
	}
	return "none"
}

// Check is one technical sign.
type Check string

// The signs a frame can be read by.
const (
	// Trend: EMA 9 over the EMA 21 and the close over the EMA 21, or both under.
	Trend Check = "trend"
	// Momentum: RSI 14 over 50 with the MACD line over zero, or both under.
	Momentum Check = "momentum"
	// VWAP: the close over the VWAP of the session, or under.
	VWAP Check = "vwap"
	// Structure: the last two swing highs and lows both higher, or both lower.
	Structure Check = "structure"
	// Volume: the last bar traded over its 20-bar average; it points the way
	// the bar closed.
	Volume Check = "volume"
)

// Rules tells which signs each frame is read by.
type Rules struct {
	Frames map[market.Timeframe][]Check
}

// DefaultRules reads the context frames by trend, momentum and structure,
// and the entry frames by trend, momentum and VWAP, with the volume of the
// minute bar.
func DefaultRules() Rules {
	context := []Check{Trend, Momentum, Structure}
	entry := []Check{Trend, Momentum, VWAP}
	return Rules{Frames: map[market.Timeframe][]Check{
		market.H1: context, market.M30: context, market.M15: context,
		market.M5: entry, market.M1: append(append([]Check(nil), entry...), Volume),
		market.S30: entry, market.S5: entry,
	}}
}

// Input is what the signs are read from: the closed bars of each frame, the
// oldest first, and the minute bars of the session for the VWAP.
type Input struct {
	Bars    map[market.Timeframe][]market.Bar
	Session []market.Bar
	// Levels are the prices of the day the signs of the levels read.
	Levels Levels
	// Just tunes the sign just.
	Just JustRule
	// Velez tunes the sign velez.
	Velez VelezRule
}

// tuning is the rules of the signs that take some.
type tuning struct {
	just  JustRule
	velez VelezRule
}

func (in Input) tuning() tuning { return tuning{just: in.Just, velez: in.Velez} }

// minBars is the history a frame needs for every sign.
const minBars = 35

// Vote is the reading of one sign of one frame.
type Vote struct {
	Frame     market.Timeframe
	Check     Check
	Direction Direction
	Detail    string
}

// FrameReading is the votes of one frame.
type FrameReading struct {
	Frame market.Timeframe
	Ready bool
	Votes []Vote
}

// Assessment is the reading of every frame.
type Assessment struct {
	Frames []FrameReading
	// Ready is false when a frame has too little history to be read.
	Ready bool
	// Direction is the way most signs point.
	Direction Direction
	// Score is the share of signs that point the Direction, from 0 to 100.
	Score int
	// Agree is true only when every sign of every frame points the Direction.
	Agree bool
}

// Against lists the signs that do not point the Direction.
func (a Assessment) Against() []string {
	var out []string
	for _, f := range a.Frames {
		if !f.Ready {
			out = append(out, fmt.Sprintf("%s: too little history", f.Frame))
		}
		for _, v := range f.Votes {
			if v.Direction != a.Direction || a.Direction == None {
				out = append(out, fmt.Sprintf("%s %s: %s (%s)", v.Frame, v.Check, v.Direction, v.Detail))
			}
		}
	}
	return out
}

// Assess reads every frame of the rules, the longest first.
func Assess(in Input, rules Rules) Assessment {
	return assess(in, rules, func(frame market.Timeframe, checks []Check, vwap float64) FrameReading {
		return read(frame, in.Bars[frame], in.Session, in.Levels, in.tuning(), vwap, checks)
	})
}

func assess(in Input, rules Rules, readFrame func(market.Timeframe, []Check, float64) FrameReading) Assessment {
	a := Assessment{Ready: true}
	var long, short, total int
	vwap := indicator.VWAP(in.Session)
	for _, frame := range market.Frames {
		checks, ok := rules.Frames[frame]
		if !ok {
			continue
		}
		reading := readFrame(frame, checks, vwap)
		a.Ready = a.Ready && reading.Ready
		for _, v := range reading.Votes {
			total++
			switch v.Direction {
			case Long:
				long++
			case Short:
				short++
			}
		}
		a.Frames = append(a.Frames, reading)
	}
	if total == 0 {
		a.Ready = false
		return a
	}
	switch {
	case long > short:
		a.Direction, a.Score = Long, long*100/total
	case short > long:
		a.Direction, a.Score = Short, short*100/total
	}
	a.Agree = a.Ready && a.Direction != None && a.Score == 100
	return a
}

func read(frame market.Timeframe, bars, session []market.Bar, lv Levels, t tuning, vwap float64, checks []Check) FrameReading {
	return readBy(frame, bars, session, lv, t, vwap, checks, nil)
}

// readBy reads the signs of a frame, asking known for what a sign told
// already when it is given.
func readBy(frame market.Timeframe, bars, session []market.Bar, lv Levels, t tuning, vwap float64, checks []Check, known func(Check, func() Vote) Vote) FrameReading {
	r := FrameReading{Frame: frame, Ready: len(bars) >= minBars}
	if !r.Ready {
		return r
	}
	var closes []float64
	for _, c := range checks {
		tell := func() Vote {
			if closes == nil {
				closes = indicator.Closes(bars)
			}
			return vote(c, frame, bars, closes, session, lv, t, vwap)
		}
		if known != nil {
			r.Votes = append(r.Votes, known(c, tell))
		} else {
			r.Votes = append(r.Votes, tell())
		}
	}
	return r
}

// vote is what one sign of a frame tells.
func vote(c Check, frame market.Timeframe, bars []market.Bar, closes []float64, session []market.Bar, lv Levels, t tuning, vwap float64) Vote {
	last := bars[len(bars)-1]
	v := Vote{Frame: frame, Check: c}
	switch c {
	case Trend:
		fast, slow := indicator.Last(indicator.EMA(closes, 9)), indicator.Last(indicator.EMA(closes, 21))
		close := float64(last.Close)
		v.Direction = both(fast > slow && close > slow, fast < slow && close < slow)
		v.Detail = fmt.Sprintf("EMA9 %.0f, EMA21 %.0f, close %.0f", fast, slow, close)
	case Momentum:
		rsi, macd := indicator.RSI(closes, 14), indicator.MACD(closes)
		v.Direction = both(rsi > 50 && macd.Line > 0, rsi < 50 && macd.Line < 0)
		v.Detail = fmt.Sprintf("RSI %.1f, MACD %.1f", rsi, macd.Line)
	case VWAP:
		close := float64(last.Close)
		v.Direction = both(!math.IsNaN(vwap) && close > vwap, !math.IsNaN(vwap) && close < vwap)
		v.Detail = fmt.Sprintf("close %.0f, VWAP %.0f", close, vwap)
	case Structure:
		v.Direction, v.Detail = structure(bars)
	case Volume:
		v.Direction, v.Detail = volume(bars)
	case Pullback:
		v.Direction, v.Detail = pullback(bars)
	case Cross:
		v.Direction, v.Detail = cross(bars)
	case Larry91:
		v.Direction, v.Detail = larry91(bars)
	case OpeningRange:
		v.Direction, v.Detail = openingRange(bars, session, lv)
	case Bollinger:
		v.Direction, v.Detail = bollinger(bars)
	case Donchian:
		v.Direction, v.Detail = donchian(bars)
	case RSI2:
		v.Direction, v.Detail = rsi2(bars)
	case VWAPTouch:
		v.Direction, v.Detail = vwapTouch(bars, vwap)
	case RSIBreak:
		v.Direction, v.Detail = rsiBreak(bars)
	case LevelBreak:
		v.Direction, v.Detail = levelBreak(bars, lv)
	case LevelReject:
		v.Direction, v.Detail = levelReject(bars, lv)
	case UpBar:
		v.Direction, v.Detail = upBar(bars)
	case UpBarClose:
		v.Direction, v.Detail = upBarClose(bars)
	case Just:
		v.Direction, v.Detail = just(bars, lv, t.just)
	case LevelBar:
		v.Direction, v.Detail = levelBar(bars, lv)
	case Velez:
		v.Direction, v.Detail = velez(bars, closes, t.velez)
	}
	return v
}

func both(long, short bool) Direction {
	switch {
	case long:
		return Long
	case short:
		return Short
	}
	return None
}

func structure(bars []market.Bar) (Direction, string) {
	highs, lows := indicator.Swings(bars, 2)
	if len(highs) < 2 || len(lows) < 2 {
		return None, "fewer than two swings"
	}
	h1, h2 := highs[len(highs)-2].Price, highs[len(highs)-1].Price
	l1, l2 := lows[len(lows)-2].Price, lows[len(lows)-1].Price
	detail := fmt.Sprintf("highs %d→%d, lows %d→%d", h1, h2, l1, l2)
	return both(h2 > h1 && l2 > l1, h2 < h1 && l2 < l1), detail
}

const volumeBars = 20

func volume(bars []market.Bar) (Direction, string) {
	if len(bars) <= volumeBars {
		return None, "too few bars"
	}
	last := bars[len(bars)-1]
	var sum int64
	for _, b := range bars[len(bars)-1-volumeBars : len(bars)-1] {
		sum += b.Volume
	}
	average := float64(sum) / volumeBars
	detail := fmt.Sprintf("volume %d, average %.0f", last.Volume, average)
	if float64(last.Volume) <= average {
		return None, detail
	}
	return both(last.Up(), last.Down()), detail
}
