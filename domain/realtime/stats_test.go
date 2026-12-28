package realtime_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/realtime"
)

func TestTheRealizedVolatilityAddsTheSquaredMovesOfEachSession(t *testing.T) {
	day := time.Date(2026, 12, 28, 13, 0, 0, 0, time.UTC)
	var minutes []realtime.Quote
	price := 40.0
	// Two sessions of 40 minutes, the price up and down 0.1% each minute.
	for _, start := range []time.Time{day.AddDate(0, 0, -1), day} {
		for i := range 41 {
			if i%2 == 0 {
				price = 40
			} else {
				price = 40 * 1.001
			}
			minutes = append(minutes, realtime.Quote{Last: new(price), QuotedAt: start.Add(time.Duration(i) * time.Minute)})
		}
	}
	got, ok := realtime.RealizedVolatility(minutes)
	step := math.Log(1.001)
	want := math.Sqrt(40 * step * step * 252)
	if !ok || math.Abs(got-want) > 1e-9 {
		t.Errorf("RealizedVolatility() = %v, %v, want %v", got, ok, want)
	}
	// The move between the close of one session and the next is left out.
	if _, ok := realtime.RealizedVolatility(minutes[:10]); ok {
		t.Error("ten minutes are too few")
	}
}
