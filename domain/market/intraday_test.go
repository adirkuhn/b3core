package market_test

import (
	"slices"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
)

func fiveMinutes(day, minute int, open, high, low, closing float64) market.IntradayBar {
	return market.IntradayBar{Start: calendar.At(calendar.Date(2026, 12, day), minute), Open: open, High: high, Low: low, Close: closing,
		Trades: 2, Quantity: 100, Volume: 1000}
}

func TestJoinIntraday(t *testing.T) {
	bars := []market.IntradayBar{
		fiveMinutes(17, 17*60+55, 10, 11, 9, 10),
		fiveMinutes(18, 10*60, 10, 12, 10, 11),
		fiveMinutes(18, 10*60+55, 11, 13, 8, 12),
		fiveMinutes(18, 13*60+55, 12, 12, 12, 12),
		fiveMinutes(18, 17*60+50, 12, 14, 12, 13),
		fiveMinutes(18, 18*60+5, 13, 15, 13, 14), // the closing call
	}
	for _, tt := range []struct {
		minutes int
		want    []string
	}{
		{5, []string{"17T17:55", "18T10:00", "18T10:55", "18T13:55", "18T17:50", "18T18:05"}},
		{30, []string{"17T17:30", "18T10:00", "18T10:30", "18T13:30", "18T17:30", "18T18:00"}},
		// From one hour on, candles count from the opening and the closing call belongs to the last one.
		{60, []string{"17T17:00", "18T10:00", "18T13:00", "18T17:00"}},
		{120, []string{"17T16:00", "18T10:00", "18T12:00", "18T16:00"}},
		{240, []string{"17T14:00", "18T10:00", "18T14:00"}},
	} {
		got := market.JoinIntraday(bars, tt.minutes)
		if len(got) != len(tt.want) {
			t.Fatalf("%d minutes: %d candles, want %d", tt.minutes, len(got), len(tt.want))
		}
		for i, b := range got {
			if start := b.Start.Format("02T15:04"); start != tt.want[i] {
				t.Errorf("%d minutes, candle %d starts %s, want %s", tt.minutes, i, start, tt.want[i])
			}
		}
	}
	last := market.JoinIntraday(bars, 60)[3]
	if last.Open != 12 || last.High != 15 || last.Low != 12 || last.Close != 14 || last.Trades != 4 || last.Quantity != 200 || last.Volume != 2000 {
		t.Errorf("joined = %+v", last)
	}
	if bars[1].High != 12 {
		t.Error("the input changed")
	}
}

func TestIntradayMustMatchTheDailyBar(t *testing.T) {
	day := market.IntradayDay{Ticker: "ABCD3", Bars: []market.IntradayBar{fiveMinutes(18, 600, 10, 12, 10, 11), fiveMinutes(18, 700, 11, 11, 9, 10.5)}}
	daily := market.AssetBar{Bar: chart.Bar{Open: 10, High: 12, Low: 9, Close: 10.5}, Quantity: 200}
	if !day.Matches(daily) {
		t.Error("equal days do not match")
	}
	for name, change := range map[string]func(*market.AssetBar){
		"open": func(b *market.AssetBar) { b.Open = 10.01 }, "high": func(b *market.AssetBar) { b.High = 12.01 },
		"low": func(b *market.AssetBar) { b.Low = 8.99 }, "close": func(b *market.AssetBar) { b.Close = 10.51 },
		// A hole in the middle of the day changes only the quantity.
		"quantity": func(b *market.AssetBar) { b.Quantity = 300 },
	} {
		other := daily
		change(&other)
		if day.Matches(other) {
			t.Errorf("another %s matches", name)
		}
	}
	if (market.IntradayDay{}).Matches(market.AssetBar{}) {
		t.Error("a day without trades matches")
	}
}

func TestAtIsLocalTime(t *testing.T) {
	if got := calendar.At(calendar.Date(2026, 12, 18), 605).Format(time.RFC3339); got != "2026-12-18T10:05:00-03:00" {
		t.Errorf("At() = %s", got)
	}
}

func TestProvisionalBars(t *testing.T) {
	at := func(minute int, price float64) market.MinutePrice {
		return market.MinutePrice{At: calendar.At(calendar.Date(2026, 12, 21), minute), Price: price}
	}
	got := market.ProvisionalBars([]market.MinutePrice{at(603, 41), at(604, 40.9), at(605, 41.2), at(609, 41.1), at(615, 41.3)})
	want := []market.IntradayBar{
		{Start: at(600, 0).At, Open: 41, High: 41, Low: 40.9, Close: 40.9, Provisional: true},
		{Start: at(605, 0).At, Open: 41.2, High: 41.2, Low: 41.1, Close: 41.1, Provisional: true},
		{Start: at(615, 0).At, Open: 41.3, High: 41.3, Low: 41.3, Close: 41.3, Provisional: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("ProvisionalBars() = %+v", got)
	}
	if hour := market.JoinIntraday(got, 60); len(hour) != 1 || !hour[0].Provisional || hour[0].High != 41.3 {
		t.Errorf("joined = %+v", hour)
	}
}
