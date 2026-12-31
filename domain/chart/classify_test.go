package chart_test

import (
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/adirkuhn/b3core/domain/chart"
)

// The history of the swing trades needs every setup, not only the latest.
func TestEverySetupEndsWithTheLatestOnes(t *testing.T) {
	bars := longWalk(11)
	all, latest := chart.EverySetup(bars), chart.Setups(bars)
	if len(all) <= chart.MaxSetups || len(latest) != chart.MaxSetups || !reflect.DeepEqual(all[len(all)-chart.MaxSetups:], latest) {
		t.Errorf("%d setups in all, %d latest", len(all), len(latest))
	}
}

const sixty = 60

func longWalk(seed uint64) (out []chart.Bar) {
	r := rand.New(rand.NewPCG(seed, 1))
	for len(out) < 1200 {
		out = append(out, walkOf(r)...)
	}
	return out
}

func TestClassifyReadsWhatAnalyseDecides(t *testing.T) {
	bars := longWalk(12)
	for n := sixty; n <= len(bars); n += 17 {
		full, _ := chart.Analyse(bars[:n], chart.DefaultThresholds)
		light, ok := chart.Classify(bars[:n], chart.DefaultThresholds)
		if !ok || light.Regime != full.Regime || !reflect.DeepEqual(light.Decision, full.Decision) || light.Setups != nil {
			t.Fatalf("%d sessions: %+v, want %+v", n, light.Decision, full.Decision)
		}
	}
	if _, ok := chart.Classify(bars[:sixty-1], chart.DefaultThresholds); ok {
		t.Error("a short history has no reading")
	}
}
