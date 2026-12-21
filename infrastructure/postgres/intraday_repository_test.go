package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestIntradayBars(t *testing.T) {
	resetMarket(t)
	var r postgres.MarketRepository
	candle := func(day, minute int, price float64) market.IntradayBar {
		high, _ := strconv.ParseFloat(strconv.FormatFloat(price+0.01, 'f', 3, 64), 64)
		low, _ := strconv.ParseFloat(strconv.FormatFloat(price-0.005, 'f', 3, 64), 64)
		return market.IntradayBar{Start: calendar.At(calendar.Date(2026, 12, day), minute), Open: price, High: high, Low: low,
			Close: price, Trades: 3, Quantity: 5_000_000_000, Volume: 123456789.012}
	}
	old := []market.IntradayBar{candle(17, 600, 9.5)}
	first, second := candle(18, 600, 10.01), candle(18, 1085, 10.02)
	write, read := asSystem(t, pgtest.IngestRole), asSystem(t, pgtest.AppRole)
	write(func(ctx context.Context) error {
		for _, day := range []market.Day{sampleDay(thursday, "x"), sampleDay(friday, "x")} {
			if err := r.SaveDay(ctx, day); err != nil {
				return err
			}
		}
		assets, err := r.AssetsOn(ctx, friday)
		if err != nil || len(assets) == 0 || !assets[0].Date.Equal(friday) {
			t.Errorf("AssetsOn() = %+v, %v", assets, err)
		}
		if err := r.SaveIntraday(ctx, thursday, []market.IntradayDay{{Ticker: "ABCD3", Bars: old}}, false); err != nil {
			return err
		}
		// Importing a session again replaces it, whatever the order of the candles.
		for _, bars := range [][]market.IntradayBar{{candle(18, 700, 1)}, {second, first}} {
			if err := r.SaveIntraday(ctx, friday, []market.IntradayDay{{Ticker: "ABCD3", Bars: bars}}, true); err != nil {
				return err
			}
		}
		// Only the complete session counts as imported.
		dates, err := r.FileSessionsSince(ctx, market.TradeFile, thursday)
		if len(dates) != 1 || !dates[0].Equal(friday) {
			t.Errorf("sessions = %v", dates)
		}
		return err
	})
	read(func(ctx context.Context) error {
		for _, tt := range []struct {
			day, sessions int
			want          []market.IntradayBar
		}{{18, 5, []market.IntradayBar{old[0], first, second}}, {18, 1, []market.IntradayBar{first, second}}, {17, 5, old}, {16, 5, nil}} {
			got, err := r.IntradayBars(ctx, "ABCD3", calendar.Date(2026, 12, tt.day), tt.sessions)
			if err != nil {
				return err
			}
			if len(got) != len(tt.want) || len(got) > 0 && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("until %d, %d sessions: %+v", tt.day, tt.sessions, got)
			}
		}
		return nil
	})
	if _, err := connectAs(t, pgtest.AppRole).Exec(t.Context(), "DELETE FROM intraday_bars"); err == nil {
		t.Error("the app role can delete candles")
	}
}

func TestProvisionalBarsGiveWayToTheOfficialOnes(t *testing.T) {
	resetMarket(t)
	var r postgres.MarketRepository
	bar := func(date time.Time, minute int, price float64, provisional bool) market.IntradayBar {
		b := market.IntradayBar{Start: calendar.At(date, minute), Open: price, High: price, Low: price, Close: price, Provisional: provisional}
		if !provisional {
			b.Trades, b.Quantity, b.Volume = 1, 100, 1000
		}
		return b
	}
	day := func(ticker string, bars ...market.IntradayBar) []market.IntradayDay {
		return []market.IntradayDay{{Ticker: ticker, Bars: bars}}
	}
	write, read := asSystem(t, pgtest.IngestRole), asSystem(t, pgtest.AppRole)
	official := bar(thursday, 600, 10, false)
	early, late := bar(friday, 600, 11, true), bar(friday, 605, 11.005, true)
	check := func(name string, to time.Time, sessions int, want ...market.IntradayBar) {
		t.Helper()
		read(func(ctx context.Context) error {
			got, err := r.IntradayBars(ctx, "ABCD3", to, sessions)
			if !slices.Equal(got, want) {
				t.Errorf("%s: %+v", name, got)
			}
			return err
		})
	}
	write(func(ctx context.Context) error {
		return errors.Join(r.SaveDay(ctx, sampleDay(thursday, "x")), r.SaveIntraday(ctx, thursday, day("ABCD3", official), true),
			r.SaveProvisional(ctx, day("ABCD3", early)),
			// A later update replaces the earlier one, and unknown assets are ignored.
			r.SaveProvisional(ctx, append(day("ABCD3", early, late), day("NONE3", early)...)))
	})
	check("today", friday, 5, official, early, late)
	check("last session", friday, 1, early, late)
	check("the day before", thursday, 5, official)
	final := bar(friday, 600, 12, false)
	write(func(ctx context.Context) error { return r.SaveIntraday(ctx, friday, day("ABCD3", final), false) })
	check("after the close", friday, 5, official, final)
	if _, err := connectAs(t, pgtest.AppRole).Exec(t.Context(), "UPDATE provisional_bars SET fetched_at = now()"); err == nil {
		t.Error("the app role can change provisional candles")
	}
}
