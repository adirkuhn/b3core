package realtime_test

import (
	"errors"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/realtime"
)

// now is 14:07 in São Paulo on a Tuesday.
var now = time.Date(2026, 12, 22, 17, 7, 30, 0, time.UTC)

func bar(ticker string, at time.Time, low, high float64) realtime.Bar {
	return realtime.Bar{Ticker: ticker, At: at, Open: low, High: high, Low: low, Close: high, Volume: 100}
}

func TestPushedBarsAreChecked(t *testing.T) {
	at := time.Date(2026, 12, 22, 17, 5, 0, 0, time.UTC)
	good := bar("PETR4", at, 30, 30.5)
	if err := realtime.Check([]realtime.Bar{good, bar("PETR4", at.Add(-time.Hour), 29, 30)}, now); err != nil {
		t.Errorf("good bars: %v", err)
	}
	for name, b := range map[string]realtime.Bar{
		"not aligned":    bar("PETR4", at.Add(time.Minute), 30, 31),
		"in the future":  bar("PETR4", at.Add(10*time.Minute), 30, 31),
		"too old":        bar("PETR4", at.Add(-49*time.Hour), 30, 31),
		"not a share":    bar("petr4", at, 30, 31),
		"low above high": {Ticker: "PETR4", At: at, Open: 30, High: 29, Low: 31, Close: 30},
		"close outside":  {Ticker: "PETR4", At: at, Open: 30, High: 31, Low: 29, Close: 32},
		"no price":       {Ticker: "PETR4", At: at},
		"huge":           bar("PETR4", at, 30, 2e6),
		"negative flow":  {Ticker: "PETR4", At: at, Open: 30, High: 31, Low: 29, Close: 30, Volume: -1},
	} {
		if err := realtime.Check([]realtime.Bar{b}, now); !errors.Is(err, realtime.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	many := make([]realtime.Bar, realtime.MaxBars+1)
	for i := range many {
		many[i] = good
	}
	if err := realtime.Check(many, now); !errors.Is(err, realtime.ErrInvalid) {
		t.Errorf("too many: %v", err)
	}
	if err := realtime.Check(nil, now); !errors.Is(err, realtime.ErrInvalid) {
		t.Errorf("none: %v", err)
	}
}

func TestTheBarsOfADayMakeOneBar(t *testing.T) {
	day := calendar.Today(now)
	open := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC) // 10:00 in São Paulo
	bars := []realtime.Bar{
		bar("PETR4", open.Add(-24*time.Hour), 20, 40), // the day before
		{Ticker: "PETR4", At: open.Add(5 * time.Minute), Open: 30.2, High: 30.6, Low: 30.1, Close: 30.5, Volume: 10},
		{Ticker: "PETR4", At: open, Open: 30, High: 30.4, Low: 29.8, Close: 30.2, Volume: 5},
		bar("VALE3", open, 60, 61),
	}
	got, ok := realtime.Day(bars, "PETR4", day)
	if !ok || got.Open != 30 || got.High != 30.6 || got.Low != 29.8 || got.Close != 30.5 || got.Volume != 15 || !got.Date.Equal(day) {
		t.Errorf("Day() = %+v, %v", got, ok)
	}
	if _, ok := realtime.Day(bars, "ITUB4", day); ok {
		t.Error("a share without bars has a day")
	}
}
