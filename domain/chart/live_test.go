package chart_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/adirkuhn/b3core/domain/chart"
)

// walkOf is a random history whose drift changes, to reach every regime.
func walkOf(r *rand.Rand) []chart.Bar {
	bars := make([]chart.Bar, 90)
	price, drift := 100.0, 0.0
	for i := range bars {
		if i%30 == 0 {
			drift = (r.Float64() - 0.5) * 0.02
		}
		open := price
		price *= 1 + drift + (r.Float64()-0.5)*0.03
		bars[i] = chart.Bar{Open: open, Close: price, High: math.Max(open, price) * (1 + r.Float64()*0.01),
			Low: math.Min(open, price) * (1 - r.Float64()*0.01), Volume: 1000}
	}
	return bars
}

func allMet(conditions []chart.Condition) bool {
	for _, c := range conditions {
		if !c.Met {
			return false
		}
	}
	return len(conditions) > 0
}

func TestTheConditionsAreAllMetExactlyWhenTheChartEnters(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	entered, waited := 0, 0
	for range 3000 {
		bars := walkOf(r)
		a, ok := chart.Analyse(bars, chart.DefaultThresholds)
		if !ok {
			t.Fatal("no analysis")
		}
		enter := a.Decision.Action == chart.Enter
		if enter {
			entered++
		} else {
			waited++
		}
		if got := a.Conditions(bars[len(bars)-1].Close); allMet(got) != enter {
			t.Fatalf("%s %+v: conditions %+v", a.Regime, a.Decision, got)
		}
	}
	if entered < 100 || waited < 100 {
		t.Fatalf("%d entries and %d waits prove little", entered, waited)
	}
}

func TestThePriceOfTheDayOnlyTakesAnEntryBack(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 3000 {
		bars := walkOf(r)
		a, _ := chart.Analyse(bars, chart.DefaultThresholds)
		close := bars[len(bars)-1].Close
		if got := a.DecisionAt(close); got != a.Decision {
			t.Fatalf("at the close: %+v, want %+v", got, a.Decision)
		}
		live := close * (0.9 + r.Float64()*0.2)
		got := a.DecisionAt(live)
		if a.Decision.Action == chart.Wait && got != a.Decision {
			t.Fatalf("a wait changed with the day: %+v to %+v", a.Decision, got)
		}
		if a.Decision.Action == chart.Enter && a.Regime != chart.Range && (got.Action == chart.Enter) != allMet(a.Conditions(live)) {
			t.Fatalf("%s at %v: %+v, conditions %+v", a.Regime, live, got, a.Conditions(live))
		}
	}
}

func TestAnUptrendWaitsWhileThePriceOfTheDayIsBelowItsAverage(t *testing.T) {
	a := chart.Analysis{Regime: chart.Uptrend, Support: 95, Resistance: 110,
		Indicators: chart.Indicators{SMA20: new(100.0), RSI: new(58.0), ATR: new(2.0)}, Thresholds: chart.DefaultThresholds}
	a.Decision = chart.Decide(a, 103, chart.DefaultThresholds)
	if got := a.DecisionAt(101); got != a.Decision || got.Action != chart.Enter {
		t.Errorf("above the average: %+v", got)
	}
	got := a.DecisionAt(99)
	if got.Action != chart.Wait || got.Direction != chart.Bullish || got.Reason != chart.BelowAverage || got.Trigger == nil || *got.Trigger != 100 {
		t.Errorf("below the average: %+v", got)
	}
	watch := &chart.Watch{Confirm: 104, Target: 110, Stop: new(95.0), RewardRisk: new(0.9), History: &chart.History{Episodes: 9}}
	after := watch.For(got)
	if after.Confirm != 100 || after.History != nil || after.RewardRisk != nil || after.Target != 110 || watch.Confirm != 104 {
		t.Errorf("watch after the change: %+v, before %+v", after, watch)
	}
	if watch.For(chart.Decision{Action: chart.Wait, Reason: chart.MidRange}) != nil {
		t.Error("a decision without a direction has nothing to watch")
	}
}
