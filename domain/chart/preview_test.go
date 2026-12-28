package chart

import (
	"testing"
	"time"
)

// risingAfterFalls is a rally, a fall, a weaker rally, a shorter fall and a
// rise, which breaks the line of the RSI highs before the price does.
func risingAfterFalls() []Bar {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	price := 100.0
	var bars []Bar
	for _, s := range []struct {
		n    int
		move float64
	}{{20, 0.2}, {12, 1.5}, {12, -1}, {8, 0.9}, {14, -0.5}, {12, 0.9}} {
		for range s.n {
			price += s.move
			bars = append(bars, Bar{Date: day.AddDate(0, 0, len(bars)), Open: price, High: price + 0.3, Low: price - 0.3, Close: price})
		}
	}
	return bars
}

func TestTheSessionOfNowPreviewsABreakoutOfTheRSI(t *testing.T) {
	bars := risingAfterFalls()
	found := RSIBreakouts(bars)
	if len(found) == 0 {
		t.Fatal("the prices make no breakout")
	}
	k := 0
	for i, b := range bars {
		if b.Date.Equal(found[0].Date) {
			k = i
		}
	}
	got, ok := PreviewBreakout(bars[:k], bars[k])
	if !ok || !got.Date.Equal(bars[k].Date) || got.Name != RSIEarlyBreakout || got.Direction != found[0].Direction {
		t.Errorf("PreviewBreakout() = %+v, %v, want %+v", got, ok, found[0])
	}
	if _, ok := PreviewBreakout(bars[:k-1], bars[k-1]); ok {
		t.Error("the session before previews one")
	}
	// The official bar of the day is there: nothing to preview.
	if _, ok := PreviewBreakout(bars[:k+1], bars[k]); ok {
		t.Error("a day with its bar previews one")
	}
}
