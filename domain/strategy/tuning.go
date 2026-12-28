package strategy

import "slices"

// windows are the expiries each group of strategies takes, in sessions: the
// nearest, the typical one and the farthest.
type window struct{ nearest, typical, farthest float64 }

var (
	usualWindow   = window{nearestExpiry, typicalExpiry, farthestExpiry}
	debitWindow   = window{30, 30, farthestDebit}
	premiumWindow = window{premiumNearest, premiumTypical, premiumFarthest}
	laterWindow   = window{laterMinSessions, laterTypicalSessions, laterMaxSessions}
	longWindow    = window{longMinSessions, longTypicalSessions, longMaxSessions}
)

func windowOf(structure Structure) window {
	switch {
	case longer(structure):
		return debitWindow
	case premium(structure):
		return premiumWindow
	}
	return usualWindow
}

// expiries are the parameters of a window.
func expiries(prefix string, w window, least, most float64) []Parameter {
	return []Parameter{
		{Key: prefix + "nearest_sessions", Kind: SessionsParameter, Default: w.nearest, Min: least, Max: most},
		{Key: prefix + "typical_sessions", Kind: SessionsParameter, Default: w.typical, Min: least, Max: most},
		{Key: prefix + "farthest_sessions", Kind: SessionsParameter, Default: w.farthest, Min: least, Max: most},
	}
}

func delta(key string, value, least, most float64) Parameter {
	return Parameter{Key: key, Kind: DeltaParameter, Default: value, Min: least, Max: most}
}

// parametersOf are the numbers of a strategy an admin may tune: the window of
// its expiries, then what chooses its strikes and manages it.
func parametersOf(structure Structure) []Parameter {
	out := expiries("", windowOf(structure), 1, 250)
	if twoExpiries(structure) {
		out = append(out, expiries("later_", laterWindow, 1, 250)...)
	}
	if lineStructures(structure) || chatLines(structure) {
		out = append(out, expiries("long_", longWindow, 20, 400)...)
	}
	exit := func(sessions float64) Parameter {
		return Parameter{Key: "exit_sessions", Kind: SessionsParameter, Default: sessions, Min: 0, Max: 60}
	}
	switch structure {
	case BullCallSpread, BearPutSpread:
		out = append(out, delta("least_delta", minDebitDelta, 0.05, 0.5),
			Parameter{Key: "partial_at", Kind: RatioParameter, Default: partialAt, Min: 1.05, Max: 10},
			Parameter{Key: "take_profit", Kind: RatioParameter, Default: takeProfit, Min: 1.1, Max: 10}, exit(debitExitSessions))
	case BullPutSpread, BearCallSpread:
		out = append(out, delta("lowest_delta", creditLowest, 0.03, 0.8), delta("highest_delta", creditHighest, 0.05, 0.9))
	case IronCondor:
		out = append(out, delta("lowest_delta", condorLowest, 0.03, 0.8), delta("highest_delta", condorHighest, 0.05, 0.9))
	case CoveredCall:
		out = append(out, delta("sold_delta", coveredDelta, 0.05, 0.8))
	case Collar:
		out = append(out, delta("put_delta", coveredDelta, 0.05, 0.8), delta("call_delta", coveredDelta, 0.05, 0.8))
	case CallBackspread, PutBackspread:
		out = append(out, delta("sold_delta", backspreadSold, 0.3, 0.8), delta("bought_delta", backspreadBought, 0.05, 0.5),
			exit(backspreadExitSessions))
	case ShortStrangle:
		out = append(out, delta("sold_delta", soldDelta, 0.05, 0.45))
	case LongStrangle:
		out = append(out, delta("bought_delta", boughtDelta, 0.1, 0.45),
			Parameter{Key: "use_typical_move", Kind: SwitchParameter, Default: 1, Min: 0, Max: 1},
			Parameter{Key: "straddle_over", Kind: RatioParameter, Default: straddleOver, Min: 1, Max: 3},
			Parameter{Key: "priced_over", Kind: RatioParameter, Default: priceOver, Min: 0.3, Max: 1.5})
	case LongStraddle:
		out = append(out, Parameter{Key: "priced_over", Kind: RatioParameter, Default: priceOver, Min: 0.3, Max: 1.5})
	case ShortPut, ProtectedShortCall:
		out = append(out, delta("sold_delta", premiumDelta, 0.03, 0.5))
		if structure == ProtectedShortCall {
			out = append(out, delta("protection_delta", protectionDelta, 0.01, 0.3))
		}
		out = append(out, Parameter{Key: "exit_days", Kind: DaysParameter, Default: premiumExitDays, Min: 0, Max: 60},
			Parameter{Key: "buy_back", Kind: ShareParameter, Default: premiumBuyBack, Min: 0.05, Max: 0.95})
	case PMCC, PMCP:
		out = append(out, delta("long_delta", pmccDelta, 0.6, 0.95))
	case Fence:
		out = append(out, delta("bought_delta", fenceBought, 0.2, 0.6), delta("sold_put_delta", fenceSoldPut, 0.05, 0.4),
			delta("call_delta", fenceCall, 0.05, 0.5))
	case THLStrangle:
		out = append(out, delta("sold_delta", strangleDelta, 0.1, 0.45))
	case Box:
		out = append(out, Parameter{Key: "least_cdi", Kind: RatioParameter, Default: boxShare, Min: 0.5, Max: 3})
	}
	return out
}

// ordered are the parameters whose values must not decrease, each pair the
// lower first. The second of a pair out of order is the one refused.
var ordered = [][2]string{
	{"nearest_sessions", "typical_sessions"}, {"typical_sessions", "farthest_sessions"},
	{"later_nearest_sessions", "later_typical_sessions"}, {"later_typical_sessions", "later_farthest_sessions"},
	{"long_nearest_sessions", "long_typical_sessions"}, {"long_typical_sessions", "long_farthest_sessions"},
	{"lowest_delta", "highest_delta"}, {"partial_at", "take_profit"},
}

// tuning reads the parameters of one strategy: the value an admin chose, or
// the default.
type tuning struct {
	structure Structure
	values    map[string]float64
}

func (r Rules) tuning(structure Structure) tuning {
	return tuning{structure, r.Strategies[structure].Parameters}
}

// set tells whether an admin chose a value.
func (t tuning) set(key string) (float64, bool) {
	v, ok := t.values[key]
	return v, ok
}

// of returns the value of a parameter of the strategy. Asking for one it
// does not have is a mistake of the program.
func (t tuning) of(key string) float64 {
	if v, ok := t.values[key]; ok {
		return v
	}
	params := parameters[t.structure]
	if i := slices.IndexFunc(params, func(p Parameter) bool { return p.Key == key }); i >= 0 {
		return params[i].Default
	}
	panic("strategy: " + key + " is not a parameter of " + string(t.structure))
}

func (t tuning) window(prefix string) window {
	return window{t.of(prefix + "nearest_sessions"), t.of(prefix + "typical_sessions"), t.of(prefix + "farthest_sessions")}
}
