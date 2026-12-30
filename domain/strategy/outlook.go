package strategy

import (
	"math"
	"slices"

	"github.com/adirkuhn/b3core/domain/chart"
)

// Aim is what a position wants from the price until it expires.
type Aim string

const (
	AimUp       Aim = "up"
	AimFastUp   Aim = "fast_up"
	AimDown     Aim = "down"
	AimFastDown Aim = "fast_down"
	AimSideways Aim = "sideways"
	// AimMove wants a strong move to either side.
	AimMove Aim = "move"
	// AimAny pays the same at every price, as a box does.
	AimAny Aim = "any"
)

// Fit tells whether the reading of the chart agrees with the aim.
type Fit string

const (
	FitFor     Fit = "for"
	FitAgainst Fit = "against"
	FitNeutral Fit = "neutral"
)

// TriggerKind is the close that would make the entry right.
type TriggerKind string

const (
	// ConfirmAbove and ConfirmBelow confirm the decision of the chart.
	ConfirmAbove TriggerKind = "confirm_above"
	ConfirmBelow TriggerKind = "confirm_below"
	// TurnAbove and TurnBelow undo a decision against the aim: its stop.
	TurnAbove TriggerKind = "turn_above"
	TurnBelow TriggerKind = "turn_below"
	// BackBelow and BackAbove stall a move against a sideways aim.
	BackBelow TriggerKind = "back_below"
	BackAbove TriggerKind = "back_above"
)

// Trigger is the most likely close to wait for. Wins and Cases are what the
// same reading did before on the asset, zero when it is not a confirmation.
type Trigger struct {
	Kind  TriggerKind
	Price float64
	Wins  int
	Cases int
}

// Outlook joins the aim of a position to the reading of the chart: whether it
// agrees, and whether to enter now or wait for a trigger.
type Outlook struct {
	Aim     Aim
	Fit     Fit
	Reason  chart.Reason
	Now     bool
	Trigger *Trigger
	// Evidence is what the reading rests on, nil in suggestions made before it.
	Evidence *Evidence
}

// Evidence is what the chart showed when it was read: the conditions of an
// entry, the other checks, and what to follow next.
type Evidence struct {
	// Close is that of the last session, which the checks and the indicators
	// describe. Price is what the conditions were read at: the close, or the
	// price of the day of a live idea.
	Close, Price float64
	Regime       chart.Regime
	Score        float64
	Support      float64
	Resistance   float64
	Conditions   []chart.Condition
	Checks       []chart.Check
	Indicators   chart.Indicators
	// Watch is nil without a direction.
	Watch *chart.Watch
}

// AimOf reads the result at expiry one and two moves away from the spot to
// each side. A position that gains with a move and loses at an unchanged
// price, having paid for it, needs the move before it expires: a fast one.
func AimOf(p Position, spot, move float64) Aim {
	base := p.ProfitAt(spot)
	eps := 1e-9 * math.Max(1, spot)
	if !slices.ContainsFunc(p.samples(), func(at float64) bool { return math.Abs(p.ProfitAt(at)-base) > eps }) &&
		math.Abs(p.slopeAbove()) < eps {
		return AimAny
	}
	var gainsUp, gainsDown, losesUp, losesDown bool
	for _, n := range []float64{1, 2} {
		up, down := p.ProfitAt(spot+n*move), p.ProfitAt(spot-n*move)
		gainsUp, gainsDown = gainsUp || up > base+eps, gainsDown || down > base+eps
		losesUp, losesDown = losesUp || up < base-eps, losesDown || down < base-eps
	}
	fast := base < 0 && p.Cost() > 0
	switch {
	case gainsUp && gainsDown:
		return AimMove
	case gainsUp:
		if fast {
			return AimFastUp
		}
		return AimUp
	case gainsDown:
		if fast {
			return AimFastDown
		}
		return AimDown
	case losesDown && !losesUp:
		return AimUp
	case losesUp && !losesDown:
		return AimDown
	}
	return AimSideways
}

func directionOf(a Aim) chart.Direction {
	switch a {
	case AimUp, AimFastUp:
		return chart.Bullish
	case AimDown, AimFastDown:
		return chart.Bearish
	}
	return ""
}

// OutlookOf tells the outlook of a position under the decision of the chart
// and its plan, which is nil without a direction.
func OutlookOf(p Position, spot, move float64, d chart.Decision, w *chart.Watch) Outlook {
	o := Outlook{Aim: AimOf(p, spot, move), Reason: d.Reason}
	want := directionOf(o.Aim)
	switch {
	case o.Aim == AimMove || o.Aim == AimAny:
		o.Fit, o.Now = FitNeutral, true
	case o.Aim == AimSideways:
		switch {
		case d.Direction == "":
			o.Fit, o.Now = FitFor, true
		case d.Action == chart.Enter:
			o.Fit = FitAgainst
			if w != nil {
				kind := BackBelow
				if d.Direction == chart.Bearish {
					kind = BackAbove
				}
				o.Trigger = &Trigger{Kind: kind, Price: w.Confirm}
			}
		default:
			o.Fit, o.Now = FitNeutral, true
		}
	case d.Direction == want:
		o.Fit = FitFor
		if d.Action == chart.Enter {
			o.Now = true
		} else if w != nil {
			kind := ConfirmAbove
			if want == chart.Bearish {
				kind = ConfirmBelow
			}
			o.Trigger = &Trigger{Kind: kind, Price: w.Confirm}
			if w.History != nil {
				o.Trigger.Wins, o.Trigger.Cases = w.History.Target, w.History.Episodes
			}
		}
	case d.Direction == "":
		o.Fit = FitNeutral
	default:
		o.Fit = FitAgainst
		if stop := failure(d, w); stop != nil {
			kind := TurnAbove
			if want == chart.Bearish {
				kind = TurnBelow
			}
			o.Trigger = &Trigger{Kind: kind, Price: *stop}
		}
	}
	return o
}

// OutlookAt is the outlook of a position at a price of the day, after a
// session that ended at close. The day may take an entry back, never allow one.
func OutlookAt(p Position, a chart.Analysis, w *chart.Watch, close, price, move float64) Outlook {
	o := OutlookOf(p, price, move, a.Decision, w)
	if d := a.DecisionAt(price); o.Now && d != a.Decision {
		if w != nil {
			w = w.For(d)
		}
		o = OutlookOf(p, price, move, d, w)
	}
	o.Evidence = &Evidence{Close: close, Price: price, Regime: a.Regime, Score: a.Score, Support: a.Support, Resistance: a.Resistance,
		Conditions: a.Conditions(price), Checks: a.Checks, Indicators: a.Indicators, Watch: w}
	return o
}

// failure is where the decision of the chart fails: the stop of its plan.
func failure(d chart.Decision, w *chart.Watch) *float64 {
	if w != nil && w.Stop != nil {
		return w.Stop
	}
	return d.Trigger
}
