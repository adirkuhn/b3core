package market_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
)

func TestResampleBars(t *testing.T) {
	day := func(d string, o, h, l, c float64, trades int, quantity int64, volume float64, iv *float64) market.AssetBar {
		date, _ := time.Parse(time.DateOnly, d)
		return market.AssetBar{Asset: market.Asset{Ticker: "ABCD3"}, Bar: chart.Bar{Date: date, Open: o, High: h, Low: l, Close: c, Volume: volume},
			Average: volume / float64(quantity), Trades: trades, Quantity: quantity, Volatility: iv}
	}
	daily := []market.AssetBar{
		day("2026-11-30", 10, 12, 9, 11, 5, 100, 1000, new(0.3)),
		day("2026-12-02", 11, 13, 10, 12, 7, 300, 3600, nil),
		day("2026-12-07", 12, 12, 11, 11.5, 1, 10, 115, new(0.25)),
	}
	weeks := market.ResampleBars(daily, chart.Weekly)
	if len(weeks) != 2 {
		t.Fatalf("weeks = %+v", weeks)
	}
	w := weeks[0]
	if w.Ticker != "ABCD3" || !w.Date.Equal(daily[0].Date) || w.Open != 10 || w.High != 13 || w.Low != 9 || w.Close != 12 ||
		w.Trades != 12 || w.Quantity != 400 || w.Volume != 4600 || w.Average != 11.5 || w.Volatility == nil || *w.Volatility != 0.3 {
		t.Errorf("week = %+v", w)
	}
	if got := market.ResampleBars(daily, chart.Monthly); len(got) != 2 || got[1].Close != 11.5 {
		t.Errorf("months = %+v", got)
	}
	if got := market.ResampleBars(daily, chart.Daily); len(got) != 3 {
		t.Errorf("days = %+v", got)
	}
}
