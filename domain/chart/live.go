package chart

import "math"

// ConditionName is one rule that an entry needs.
type ConditionName string

// The conditions of a trend and of a reversal, and those of a range.
const (
	// TrendAgrees compares the checks that support the regime with all of them.
	TrendAgrees      ConditionName = "trend"
	AboveTheAverage  ConditionName = "price_above_average"
	BelowTheAverage  ConditionName = "price_below_average"
	RSINotOverbought ConditionName = "rsi_not_overbought"
	RSINotOversold   ConditionName = "rsi_not_oversold"
	// AtSupport and AtResistance compare the distance to the edge of 20
	// sessions with a usual day (ATR).
	AtSupport    ConditionName = "near_support"
	AtResistance ConditionName = "near_resistance"
	// RoomToOther compares the way to the other edge with twice the risk.
	RoomToOther ConditionName = "room"
	// EdgeHeld compares how far 50 sessions went beyond the edge with a usual day.
	EdgeHeld ConditionName = "edge_held"
)

// Condition is one rule that an entry needs: whether a value stands against
// its limit.
type Condition struct {
	Name         ConditionName
	Met          bool
	Value, Limit float64
}

// Conditions are the rules of Decide for the regime at a price. The chart
// enters exactly when all of them are met. There are none without the
// indicators they read.
func (a Analysis) Conditions(price float64) []Condition {
	i := a.Indicators
	if i.SMA20 == nil || i.RSI == nil || i.ATR == nil {
		return nil
	}
	if a.Regime == Range {
		return a.rangeConditions(price, *i.ATR)
	}
	average, rsi := *i.SMA20, *i.RSI
	trend := Condition{TrendAgrees, true, float64(count(a.Checks)), float64(len(a.Checks))}
	if a.Regime == Downtrend || a.Regime == BearishReversal {
		return []Condition{trend, {BelowTheAverage, price <= average, price, average},
			{RSINotOversold, rsi >= a.Thresholds.Oversold, rsi, a.Thresholds.Oversold}}
	}
	return []Condition{trend, {AboveTheAverage, price >= average, price, average},
		{RSINotOverbought, rsi <= a.Thresholds.Overbought, rsi, a.Thresholds.Overbought}}
}

func (a Analysis) rangeConditions(price, atr float64) []Condition {
	name, near, far := AtSupport, price-a.Support, a.Resistance-price
	beyond := func(e Extremes) float64 { return a.Support - e.Low }
	if near > atr {
		name, near, far = AtResistance, far, near
		beyond = func(e Extremes) float64 { return e.High - a.Resistance }
	}
	needed := minRoom * max(near, atr)
	out := []Condition{{name, near <= atr, near, atr}, {RoomToOther, far >= needed, far, needed}}
	for _, e := range a.Ranges {
		if e.Sessions == confirmBars {
			out = append(out, Condition{EdgeHeld, beyond(e) <= atr, math.Max(beyond(e), 0), atr})
		}
	}
	return out
}

// DecisionAt reads the decision of the last session again at a price of the
// day. The day only takes an entry back: a wait needs a close to end.
func (a Analysis) DecisionAt(price float64) Decision {
	if a.Decision.Action != Enter {
		return a.Decision
	}
	now := Decide(a, price, a.Thresholds)
	switch {
	case now.Action == Wait:
		return now
	case now.Direction != a.Decision.Direction:
		return Decision{Action: Wait, Reason: MidRange}
	}
	return a.Decision
}

// For is what to watch after the price of the day took an entry back. The
// history and the reward were those of the entry. It is nil for a decision
// without a direction.
func (w Watch) For(d Decision) *Watch {
	if d.Direction == "" {
		return nil
	}
	if d.Trigger != nil {
		w.Confirm = *d.Trigger
	}
	w.History, w.RewardRisk = nil, nil
	return &w
}
