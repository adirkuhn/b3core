package chart

// Action is what the chart suggests to do now.
type Action string

// The actions.
const (
	Enter Action = "enter"
	Wait  Action = "wait"
)

// Direction is the side of an idea.
type Direction string

// The directions. A decision in the middle of a range has none.
const (
	Bullish Direction = "bullish"
	Bearish Direction = "bearish"
)

// Reason explains a decision.
type Reason string

// The reasons.
const (
	AboveAverage   Reason = "above_average"
	BelowAverage   Reason = "below_average"
	Overbought     Reason = "overbought"
	Oversold       Reason = "oversold"
	NearSupport    Reason = "near_support"
	NearResistance Reason = "near_resistance"
	MidRange       Reason = "mid_range"
	// WeakSupport and WeakResistance: longer ranges went beyond the edge.
	WeakSupport    Reason = "weak_support"
	WeakResistance Reason = "weak_resistance"
	// LittleRoom: the other edge is closer than twice the risk.
	LittleRoom  Reason = "little_room"
	Unconfirmed Reason = "unconfirmed"
)

// Decision says whether to enter now or wait, and the price that matters: the
// stop of an entry, or the price that would allow one.
type Decision struct {
	Action    Action
	Direction Direction
	Reason    Reason
	Trigger   *float64
	// Held is the longest range, in sessions, that shares the edge of a sideways entry.
	Held int
}

// Decide reads the regime against the 20-day average, the RSI and a usual day's
// range (ATR). A trend is entered on the side of its average and not after it
// ran too far; a range is entered near an edge that held for
// 50 sessions, with room to the other; a reversal once the price
// crossed the average.
func Decide(a Analysis, close float64, t Thresholds) Decision {
	i := a.Indicators
	if i.SMA20 == nil || i.RSI == nil || i.ATR == nil {
		return Decision{Action: Wait, Reason: MidRange}
	}
	average, rsi, atr := *i.SMA20, *i.RSI, *i.ATR
	bullish := func() Decision {
		switch {
		case rsi > t.Overbought:
			return Decision{Wait, Bullish, Overbought, new(average), 0}
		case close >= average:
			return Decision{Enter, Bullish, AboveAverage, new(a.Support), 0}
		default:
			return Decision{Wait, Bullish, BelowAverage, new(average), 0}
		}
	}
	bearish := func() Decision {
		switch {
		case rsi < t.Oversold:
			return Decision{Wait, Bearish, Oversold, new(average), 0}
		case close <= average:
			return Decision{Enter, Bearish, BelowAverage, new(average + atr), 0}
		default:
			return Decision{Wait, Bearish, AboveAverage, new(average), 0}
		}
	}
	switch a.Regime {
	case Uptrend:
		return bullish()
	case Downtrend:
		return bearish()
	case BullishReversal:
		if close < average {
			return Decision{Wait, Bullish, Unconfirmed, new(average), 0}
		}
		return bullish()
	case BearishReversal:
		if close > average {
			return Decision{Wait, Bearish, Unconfirmed, new(average), 0}
		}
		return bearish()
	default:
		return decideSideways(a, close, atr)
	}
}
