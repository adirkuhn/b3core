package strategy_test

import (
	"testing"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
)

func TestTheAimOfAPositionComesFromItsResultAtExpiry(t *testing.T) {
	const spot, move = 40.0, 2.0
	buy, sell := strategy.Buy, strategy.Sell
	cases := map[string]struct {
		legs strategy.Position
		want strategy.Aim
	}{
		"a call bought out of the money needs a rise before it expires": {
			strategy.Position{option(buy, strategy.Call, 42, 0.5)}, strategy.AimFastUp},
		"a bull put spread wins while the price does not fall": {
			strategy.Position{option(sell, strategy.Put, 38, 1), option(buy, strategy.Put, 36, 0.4)}, strategy.AimUp},
		"a bull call spread in the money gains with a rise": {
			strategy.Position{option(buy, strategy.Call, 38, 2.6), option(sell, strategy.Call, 42, 0.6)}, strategy.AimUp},
		"a put bought out of the money needs a fall before it expires": {
			strategy.Position{option(buy, strategy.Put, 38, 0.5)}, strategy.AimFastDown},
		"a bear call spread wins while the price does not rise": {
			strategy.Position{option(sell, strategy.Call, 42, 1), option(buy, strategy.Call, 44, 0.4)}, strategy.AimDown},
		"an iron condor wins while the price stays": {
			strategy.Position{option(sell, strategy.Put, 38, 0.6), option(buy, strategy.Put, 36, 0.2),
				option(sell, strategy.Call, 42, 0.6), option(buy, strategy.Call, 44, 0.2)}, strategy.AimSideways},
		"a straddle wants a strong move to either side": {
			strategy.Position{option(buy, strategy.Call, 40, 1), option(buy, strategy.Put, 40, 1)}, strategy.AimMove},
		"a box pays the same at every price": {
			strategy.Position{option(buy, strategy.Call, 38, 2.4), option(sell, strategy.Call, 42, 0.5),
				option(buy, strategy.Put, 42, 2.5), option(sell, strategy.Put, 38, 0.5)}, strategy.AimAny},
		"a wide condor flat near the price still wants it to stay": {
			strategy.Position{option(sell, strategy.Put, 30, 0.6), option(buy, strategy.Put, 28, 0.2),
				option(sell, strategy.Call, 50, 0.6), option(buy, strategy.Call, 52, 0.2)}, strategy.AimSideways},
	}
	for name, c := range cases {
		if got := strategy.AimOf(c.legs, spot, move); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}

func TestTheOutlookSaysWhetherTheChartAgreesAndWhenToEnter(t *testing.T) {
	const spot, move = 40.0, 2.0
	rise := strategy.Position{option(strategy.Buy, strategy.Call, 38, 2.6), option(strategy.Sell, strategy.Call, 42, 0.6)}
	stay := strategy.Position{option(strategy.Sell, strategy.Put, 38, 0.6), option(strategy.Buy, strategy.Put, 36, 0.2),
		option(strategy.Sell, strategy.Call, 42, 0.6), option(strategy.Buy, strategy.Call, 44, 0.2)}
	stop, trigger := 38.7, 38.7
	watch := &chart.Watch{Confirm: 41.21, Stop: &stop, History: &chart.History{Episodes: 29, Target: 14, Stop: 12}}
	enter := chart.Decision{Action: chart.Enter, Direction: chart.Bullish, Reason: chart.AboveAverage, Trigger: &trigger}
	wait := chart.Decision{Action: chart.Wait, Direction: chart.Bullish, Reason: chart.Unconfirmed, Trigger: &trigger}
	fall := chart.Decision{Action: chart.Enter, Direction: chart.Bearish, Reason: chart.BelowAverage, Trigger: &trigger}
	none := chart.Decision{Action: chart.Wait, Reason: chart.MidRange}

	got := strategy.OutlookOf(rise, spot, move, enter, watch)
	if got.Aim != strategy.AimUp || got.Fit != strategy.FitFor || !got.Now || got.Trigger != nil || got.Reason != chart.AboveAverage {
		t.Errorf("a rise the chart enters: %+v", got)
	}
	got = strategy.OutlookOf(rise, spot, move, wait, watch)
	if got.Fit != strategy.FitFor || got.Now || got.Trigger == nil ||
		*got.Trigger != (strategy.Trigger{Kind: strategy.ConfirmAbove, Price: 41.21, Wins: 14, Cases: 29}) {
		t.Errorf("a rise the chart waits for: %+v %+v", got, got.Trigger)
	}
	got = strategy.OutlookOf(rise, spot, move, fall, watch)
	if got.Fit != strategy.FitAgainst || got.Now || got.Trigger == nil ||
		*got.Trigger != (strategy.Trigger{Kind: strategy.TurnAbove, Price: 38.7}) {
		t.Errorf("a rise against a fall waits for the fall to fail: %+v %+v", got, got.Trigger)
	}
	got = strategy.OutlookOf(rise, spot, move, none, nil)
	if got.Fit != strategy.FitNeutral || got.Now || got.Trigger != nil {
		t.Errorf("a rise without a direction of the chart: %+v", got)
	}
	box := strategy.Position{option(strategy.Buy, strategy.Call, 38, 2.4), option(strategy.Sell, strategy.Call, 42, 0.5),
		option(strategy.Buy, strategy.Put, 42, 2.5), option(strategy.Sell, strategy.Put, 38, 0.5)}
	for _, d := range []chart.Decision{enter, fall, none} {
		got = strategy.OutlookOf(box, spot, move, d, watch)
		if got.Aim != strategy.AimAny || got.Fit != strategy.FitNeutral || !got.Now || got.Trigger != nil {
			t.Errorf("a box whatever the chart (%s): %+v", d.Direction, got)
		}
	}
	got = strategy.OutlookOf(stay, spot, move, none, nil)
	if got.Aim != strategy.AimSideways || got.Fit != strategy.FitFor || !got.Now {
		t.Errorf("a range the chart sees: %+v", got)
	}
	got = strategy.OutlookOf(stay, spot, move, enter, watch)
	if got.Fit != strategy.FitAgainst || got.Now || got.Trigger == nil ||
		*got.Trigger != (strategy.Trigger{Kind: strategy.BackBelow, Price: 41.21}) {
		t.Errorf("a range against a rise waits for the rise to stall: %+v %+v", got, got.Trigger)
	}
}

func TestThePriceOfTheDayTakesBackAnOutlookThatEntersNow(t *testing.T) {
	const move = 2.0
	rise := strategy.Position{option(strategy.Buy, strategy.Call, 38, 2.6), option(strategy.Sell, strategy.Call, 42, 0.6)}
	a := chart.Analysis{Regime: chart.Uptrend, Score: 0.8, Support: 37, Resistance: 43, Thresholds: chart.DefaultThresholds,
		Checks:     []chart.Check{{Name: "strong_trend", Supports: true}, {Name: "beyond_sma200"}},
		Indicators: chart.Indicators{SMA20: new(39.5), RSI: new(58.0), ATR: new(0.8)}}
	a.Decision = chart.Decide(a, 40, chart.DefaultThresholds)
	watch := &chart.Watch{Confirm: 40.6, Target: 43, Stop: new(37.0)}

	got := strategy.OutlookAt(rise, a, watch, 40, 40.2, move)
	if !got.Now || got.Evidence == nil || got.Evidence.Close != 40 || got.Evidence.Price != 40.2 || got.Evidence.Watch.Confirm != 40.6 ||
		len(got.Evidence.Conditions) != 3 || !got.Evidence.Conditions[1].Met || len(got.Evidence.Checks) != 2 || got.Evidence.Regime != chart.Uptrend {
		t.Errorf("above the average: %+v %+v", got, got.Evidence)
	}
	got = strategy.OutlookAt(rise, a, watch, 40, 39, move)
	if got.Now || got.Fit != strategy.FitFor || got.Reason != chart.BelowAverage || got.Trigger == nil ||
		*got.Trigger != (strategy.Trigger{Kind: strategy.ConfirmAbove, Price: 39.5}) || got.Evidence.Conditions[1].Met {
		t.Errorf("below the average: %+v %+v", got, got.Trigger)
	}
	// A wait at the close needs a close to end, whatever the day does.
	a.Decision = chart.Decide(a, 39, chart.DefaultThresholds)
	if got = strategy.OutlookAt(rise, a, watch, 39, 41, move); got.Now {
		t.Errorf("a wait ended during the day: %+v", got)
	}
}

func TestThePriceOfTheDayDoesNotReleaseAnIdeaThatWantsARange(t *testing.T) {
	stay := strategy.Position{option(strategy.Sell, strategy.Put, 38, 0.6), option(strategy.Buy, strategy.Put, 36, 0.2),
		option(strategy.Sell, strategy.Call, 42, 0.6), option(strategy.Buy, strategy.Call, 44, 0.2)}
	a := chart.Analysis{Regime: chart.Uptrend, Support: 37, Resistance: 43, Thresholds: chart.DefaultThresholds,
		Indicators: chart.Indicators{SMA20: new(39.5), RSI: new(58.0), ATR: new(0.8)}}
	a.Decision = chart.Decide(a, 40, chart.DefaultThresholds)
	watch := &chart.Watch{Confirm: 40.6, Target: 43}
	if got := strategy.OutlookAt(stay, a, watch, 40, 39, 2); got.Now || got.Trigger == nil || got.Trigger.Kind != strategy.BackBelow {
		t.Errorf("a range idea entered against a trend: %+v", got)
	}
}
