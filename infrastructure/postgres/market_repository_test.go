package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func openAs(t *testing.T, role string) *gorm.DB {
	t.Helper()
	db, err := postgres.Open(pgtest.RoleDSN(t, role))
	if err != nil {
		t.Fatal(err)
	}
	// The pool closes with the test, so that the tests of the package do not
	// use up the connections of the server.
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

// asSystem returns a function that works in a transaction of the system tenant.
func asSystem(t *testing.T, role string) func(func(context.Context) error) {
	t.Helper()
	transactor := postgres.NewTransactor(openAs(t, role))
	return func(fn func(context.Context) error) {
		t.Helper()
		if err := transactor.WithTenant(t.Context(), settings.SystemTenant, fn); err != nil {
			t.Fatal(err)
		}
	}
}

func resetMarket(t *testing.T) {
	t.Helper()
	exec(t, pgtest.ConnectAsAdmin(t), "TRUNCATE assets, daily_bars, intraday_bars, provisional_bars, option_prices, options, b3_file_sessions, risk_free_rates, delayed_quotes, job_runs, strategy_scenarios, suggestions, trades, trade_legs, notifications, option_delayed_quotes")
}

var (
	thursday = calendar.Date(2026, 12, 17)
	friday   = calendar.Date(2026, 12, 18)
	january  = calendar.Date(2027, 1, 15)
)

func sampleDay(date time.Time, name string) market.Day {
	asset := func(ticker string, kind market.AssetKind, volatility *float64) market.AssetBar {
		return market.AssetBar{Asset: market.Asset{Ticker: ticker, ISIN: "BR" + ticker, Name: name, Class: "ON", Kind: kind},
			Bar:     chart.Bar{Date: date, Open: 10, High: 12, Low: 9, Close: 11, Volume: 1234.5, Distribution: 132},
			Average: 10.5, Trades: 7, Quantity: 900, Volatility: volatility}
	}
	option := market.OptionQuote{Ticker: "ABCDA110", Expiry: january, Date: date, Underlying: "ABCD3", Kind: pricing.Call, Style: market.European,
		Strike: 11, Open: 1, High: 2, Low: 0.5, Close: 1.5, Bid: new(1.4), Trades: 3, Quantity: 100, Volume: 150, Spot: 11}
	// Only the volatility is stored. The Greeks follow from it and the rate.
	option.Valuation = new(market.NewValuation(option, 0.3, sampleSelic))
	unvalued := option
	unvalued.Ticker, unvalued.Strike, unvalued.Bid, unvalued.Valuation = "ABCDA100", 10, nil, nil
	// Prices below one cent and in index points must stay exact.
	unvalued.Open, unvalued.High, unvalued.Low, unvalued.Close, unvalued.Ask = 0.0143, 336170.5, 0.0001, 0.0142, new(0.0151)
	unvalued.Volume = 1462332801.37
	if date.Equal(thursday) {
		// B3 lowers strikes after dividends, so the strike belongs to the day.
		unvalued.Strike = 10.25
		// An older day saved later must not bring back an old style.
		option.Style = market.American
	}
	return market.Day{Date: date, Options: []market.OptionQuote{option, unvalued},
		Assets: []market.AssetBar{asset("ABCD3", market.Stock, new(0.25)), asset("XFUN11", market.Fund, nil)}}
}

const sampleSelic = 0.1365

func TestMarketRepository(t *testing.T) {
	resetMarket(t)
	write, read := asSystem(t, pgtest.IngestRole), asSystem(t, pgtest.AppRole)
	var r postgres.MarketRepository
	write(func(ctx context.Context) error {
		if err := r.SaveRates(ctx, []market.Rate{{Date: thursday, Selic: sampleSelic}}); err != nil {
			return err
		}
		changed := sampleDay(friday, "NEW 100%")
		changed.Assets[0].Close = 999
		return errors.Join(r.SaveDay(ctx, changed), r.SaveDay(ctx, sampleDay(friday, "NEW 100%")), r.SaveDay(ctx, sampleDay(thursday, "OLD")))
	})
	want := sampleDay(friday, "NEW 100%")

	read(func(ctx context.Context) error {
		got, err := r.Asset(ctx, "ABCD3")
		if !reflect.DeepEqual(got, want.Assets[0]) {
			t.Errorf("Asset() = %+v\nwant %+v", got, want.Assets[0])
		}
		return err
	})
	read(func(ctx context.Context) error {
		if _, err := r.Asset(ctx, "NOPE3"); !errors.Is(err, market.ErrAssetNotFound) {
			t.Errorf("unknown asset: %v", err)
		}
		if last, err := r.LastSession(ctx); err != nil || !last.Equal(friday) {
			t.Errorf("LastSession() = %v, %v, want %v", last, err, friday)
		}
		for name, tt := range map[string]struct {
			filter market.AssetFilter
			want   []string
		}{
			"all":       {market.AssetFilter{Limit: 9}, []string{"ABCD3", "XFUN11"}},
			"limit":     {market.AssetFilter{Limit: 1}, []string{"ABCD3"}},
			"after":     {market.AssetFilter{Limit: 9, After: "ABCD3"}, []string{"XFUN11"}},
			"kind":      {market.AssetFilter{Limit: 9, Kind: market.Fund}, []string{"XFUN11"}},
			"ticker":    {market.AssetFilter{Limit: 9, Search: "abc"}, []string{"ABCD3"}},
			"name":      {market.AssetFilter{Limit: 9, Search: "100%"}, []string{"ABCD3", "XFUN11"}},
			"wildcard":  {market.AssetFilter{Limit: 9, Search: "_BCD"}, nil},
			"injection": {market.AssetFilter{Limit: 9, Search: "' OR 1=1 --"}, nil},
		} {
			got, err := r.Assets(ctx, tt.filter)
			var tickers []string
			for _, a := range got {
				tickers = append(tickers, a.Ticker)
			}
			if err != nil || !slices.Equal(tickers, tt.want) {
				t.Errorf("%s: %v, %v, want %v", name, tickers, err, tt.want)
			}
		}
		return nil
	})
	read(func(ctx context.Context) error {
		bars, err := r.Bars(ctx, "ABCD3", friday, 5)
		if len(bars) != 2 || !bars[0].Date.Equal(thursday) || !bars[1].Date.Equal(friday) {
			t.Errorf("Bars() = %+v", bars)
		}
		if one, _ := r.Bars(ctx, "ABCD3", friday, 1); len(one) != 1 || !one[0].Date.Equal(friday) {
			t.Errorf("last bar = %+v", one)
		}
		if old, _ := r.Bars(ctx, "ABCD3", thursday, 5); len(old) != 1 {
			t.Errorf("until Thursday = %+v", old)
		}
		return err
	})
	read(func(ctx context.Context) error {
		expiries, err := r.Expiries(ctx, "ABCD3")
		if len(expiries) != 1 || !expiries[0].Equal(january) {
			t.Errorf("Expiries() = %v", expiries)
		}
		chain, chainErr := r.Chain(ctx, "ABCD3", january)
		want.Options[0].UnderlyingISIN, want.Options[1].UnderlyingISIN = "", ""
		if len(chain) != 2 || !reflect.DeepEqual(chain[0], want.Options[1]) || !reflect.DeepEqual(chain[1], want.Options[0]) {
			t.Errorf("Chain() = %+v", chain)
		}
		option, optionErr := r.Option(ctx, "ABCDA110", january)
		if !option.Date.Equal(friday) || option.Valuation == nil {
			t.Errorf("Option() = %+v", option)
		}
		old, oldErr := r.OptionsOn(ctx, "ABCD3", thursday)
		if len(old) != 2 || old[0].Strike != 10.25 || !old[0].Date.Equal(thursday) {
			t.Errorf("OptionsOn(Thursday) = %+v, %v", old, oldErr)
		}
		if _, err := r.Option(ctx, "ABCDA110", friday); !errors.Is(err, market.ErrOptionNotFound) {
			t.Errorf("other expiry: %v", err)
		}
		return errors.Join(err, chainErr, optionErr)
	})
	read(func(ctx context.Context) error {
		closes, err := r.OptionCloses(ctx, january, []string{"ABCDA110", "ABCDA100", "NOPE"}, friday)
		want := []strategy.LegClose{{Ticker: "ABCDA100", Date: friday, Close: 0.0142, Strike: 10}, {Ticker: "ABCDA110", Date: friday, Close: 1.5, Strike: 11}}
		if !reflect.DeepEqual(closes, want) {
			t.Errorf("OptionCloses(from Friday) = %+v", closes)
		}
		if all, _ := r.OptionCloses(ctx, january, []string{"ABCDA110"}, thursday); len(all) != 2 || !all[0].Date.Equal(thursday) {
			t.Errorf("OptionCloses(from Thursday) = %+v", all)
		}
		if other, _ := r.OptionCloses(ctx, friday, []string{"ABCDA110"}, thursday); len(other) != 0 {
			t.Errorf("another expiry = %+v", other)
		}
		return err
	})
	write(func(ctx context.Context) error {
		// Two assets are a partial save: TestSessionsSinceLeavesOutPartialDays
		// has complete days.
		dates, err := r.SessionsSince(ctx, friday)
		if len(dates) != 0 {
			t.Errorf("SessionsSince() = %v", dates)
		}
		return err
	})
}

// TestSessionsSinceLeavesOutPartialDays: a failed import of an annual file
// once saved days with 31 assets of more than a thousand. They must count as
// missing, so that the next import completes them.
func TestSessionsSinceLeavesOutPartialDays(t *testing.T) {
	resetMarket(t)
	write := asSystem(t, pgtest.IngestRole)
	var r postgres.MarketRepository
	day := func(date time.Time, assets int) market.Day {
		d := market.Day{Date: date}
		for i := range assets {
			ticker := fmt.Sprintf("ABC%02d3", i)
			d.Assets = append(d.Assets, market.AssetBar{Asset: market.Asset{Ticker: ticker, ISIN: "BR" + ticker, Name: "ABC", Class: "ON", Kind: market.Stock},
				Bar: chart.Bar{Date: date, Open: 10, High: 10, Low: 10, Close: 10}})
		}
		return d
	}
	dates := []time.Time{calendar.Date(2021, 1, 4), calendar.Date(2021, 1, 5), calendar.Date(2021, 1, 6), calendar.Date(2021, 1, 7)}
	write(func(ctx context.Context) error {
		for i, date := range dates {
			n := 120
			if i == 1 {
				n = 3 // partial
			}
			if err := r.SaveDay(ctx, day(date, n)); err != nil {
				return err
			}
		}
		return nil
	})
	write(func(ctx context.Context) error {
		got, err := r.SessionsSince(ctx, dates[0])
		slices.SortFunc(got, time.Time.Compare)
		if len(got) != 3 || !got[0].Equal(dates[0]) || !got[1].Equal(dates[2]) {
			t.Errorf("SessionsSince() = %v", got)
		}
		return err
	})
	// A year that holds only partial days, as 2021 did at the start of its
	// import, has a low median too: an absolute floor still finds them.
	partial := []time.Time{calendar.Date(2020, 1, 2), calendar.Date(2020, 1, 3)}
	write(func(ctx context.Context) error {
		for _, date := range partial {
			if err := r.SaveDay(ctx, day(date, 31)); err != nil {
				return err
			}
		}
		got, err := r.SessionsSince(ctx, partial[0])
		if slices.ContainsFunc(got, func(d time.Time) bool { return d.Year() == 2020 }) {
			t.Errorf("SessionsSince() = %v, want no day of 2020", got)
		}
		return err
	})
}

// TestOptionSessions lists the sessions of an asset from its first option
// on, for a backtest over its history.
func TestOptionSessions(t *testing.T) {
	resetMarket(t)
	write, read := asSystem(t, pgtest.IngestRole), asSystem(t, pgtest.AppRole)
	var r postgres.MarketRepository
	early := calendar.Date(2021, 1, 4)
	write(func(ctx context.Context) error {
		// A session of the share alone, before its options were listed.
		day := sampleDay(early, "ABC")
		day.Options = nil
		for _, d := range []market.Day{day, sampleDay(thursday, "ABC"), sampleDay(friday, "ABC")} {
			if err := r.SaveDay(ctx, d); err != nil {
				return err
			}
		}
		return nil
	})
	read(func(ctx context.Context) error {
		got, err := r.OptionSessions(ctx, "ABCD3")
		if len(got) != 2 || !got[0].Equal(thursday) || !got[1].Equal(friday) {
			t.Errorf("OptionSessions() = %v", got)
		}
		if none, _ := r.OptionSessions(ctx, "XFUN11"); len(none) != 0 {
			t.Errorf("a fund without options: %v", none)
		}
		return err
	})
}

func TestOptionReferences(t *testing.T) {
	resetMarket(t)
	write, read := asSystem(t, pgtest.IngestRole), asSystem(t, pgtest.AppRole)
	var r postgres.MarketRepository
	// ABCDA120 is traded on Thursday only.
	old := sampleDay(thursday, "A")
	only := old.Options[1]
	only.Ticker, only.Strike = "ABCDA120", 12
	old.Options = append(old.Options, only)
	premiums := []market.OptionReference{
		{Ticker: "ABCDA110", Expiry: january, Kind: pricing.Call, Style: market.European, Strike: 11, ReferencePremium: new(1.45), ReferenceVolatility: new(0.31)},
		{Ticker: "ABCDA120", Expiry: january, Kind: pricing.Call, Style: market.European, Strike: 11.9, ReferencePremium: new(0.2)},
		{Ticker: "NOPEA100", Expiry: january, Kind: pricing.Call, Style: market.European, Strike: 10, ReferencePremium: new(0.1)},
	}
	report := []market.OptionReference{
		// PR names no expiry. Its bid fills a gap, but does not replace the bid of the trades.
		{Ticker: "ABCDA110", OpenInterest: new(int64(300)), Bid: new(9.0)},
		{Ticker: "ABCDA100", OpenInterest: new(int64(50)), Bid: new(1.3), Ask: new(9.0)},
		{Ticker: "ABCDA120", OpenInterest: new(int64(9))},
		{Ticker: "DIIV27F28", Bid: new(-0.065)},
	}
	write(func(ctx context.Context) error {
		if err := errors.Join(r.SaveRates(ctx, []market.Rate{{Date: thursday, Selic: sampleSelic}}),
			r.SaveDay(ctx, old), r.SaveDay(ctx, sampleDay(friday, "A"))); err != nil {
			return err
		}
		pe, err := r.SaveReferences(ctx, market.PremiumFile, friday, premiums, 1)
		if pe != 2 {
			t.Errorf("PE matched %d, want 2", pe)
		}
		pr, prErr := r.SaveReferences(ctx, market.PriceReport, friday, report, 4)
		if pr != 3 {
			t.Errorf("PR matched %d, want 3", pr)
		}
		// Importing again gives the same rows.
		_, againErr := r.SaveReferences(ctx, market.PriceReport, friday, report, 4)
		return errors.Join(err, prErr, againErr)
	})
	read(func(ctx context.Context) error {
		chain, err := r.Chain(ctx, "ABCD3", january)
		if len(chain) != 2 {
			t.Fatalf("Chain() = %+v, want only the traded options", chain)
		}
		a100, a110 := chain[0], chain[1]
		if *a100.OpenInterest != 50 || *a100.Bid != 1.3 || *a100.Ask != 0.0151 || a100.ReferencePremium != nil {
			t.Errorf("ABCDA100 = %+v", a100)
		}
		if *a110.OpenInterest != 300 || *a110.Bid != 1.4 || *a110.ReferencePremium != 1.45 || *a110.ReferenceVolatility != 0.31 {
			t.Errorf("ABCDA110 = %+v", a110)
		}
		return err
	})
	admin := pgtest.ConnectAsAdmin(t)
	if n := count(t, admin, `SELECT count(*) FROM option_quotes WHERE ticker = 'ABCDA120' AND date = $1 AND close IS NULL AND trades = 0
		AND open_interest = 9 AND reference_premium = 0.2 AND strike = 11.9`, friday); n != 1 {
		t.Errorf("rows without trades for ABCDA120 = %d, want 1", n)
	}
	write(func(ctx context.Context) error {
		dates, err := r.FileSessionsSince(ctx, market.PriceReport, thursday)
		if len(dates) != 1 || !dates[0].Equal(friday) {
			t.Errorf("FileSessionsSince() = %v", dates)
		}
		return err
	})
}

func TestRatesAndQuotes(t *testing.T) {
	resetMarket(t)
	write := asSystem(t, pgtest.IngestRole)
	var r postgres.MarketRepository
	quote := market.DelayedQuote{Ticker: "ABCD3", Price: 11, Open: 10, High: 12, Low: 9, Change: 0.01, FetchedAt: time.Now().UTC().Truncate(time.Millisecond)}
	unknown := quote
	unknown.Ticker = "NOPE3"
	option, strange := quote, quote
	option.Ticker, option.Price = "ABCDA110", 0.42
	strange.Ticker = "ABCDA999"
	write(func(ctx context.Context) error {
		return errors.Join(
			r.SaveRates(ctx, []market.Rate{{Date: thursday, Selic: 0.1365, CDI: new(0.1364)}}),
			r.SaveRates(ctx, []market.Rate{{Date: thursday, Selic: 0.14}}),
			r.SaveDay(ctx, sampleDay(friday, "A")), r.SaveQuotes(ctx, []market.DelayedQuote{quote, unknown}))
	})
	// Options are quoted apart from the assets, and only known ones.
	write(func(ctx context.Context) error { return r.SaveQuotes(ctx, []market.DelayedQuote{option, strange}) })
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) error {
		got, err := r.DelayedQuotes(ctx, []string{"ABCD3", "ABCDA110", "ABCDA999", "NOPE3"})
		if len(got) != 2 || got["ABCD3"].Price != 11 || got["ABCDA110"].Price != 0.42 || !got["ABCDA110"].FetchedAt.Equal(quote.FetchedAt) {
			t.Errorf("DelayedQuotes() = %+v", got)
		}
		return err
	})
	write(func(ctx context.Context) error {
		got, err := r.RateOn(ctx, friday)
		if got.Selic != 0.14 || got.CDI == nil || math.Abs(*got.CDI-0.1364) > 1e-12 {
			t.Errorf("RateOn() = %+v", got)
		}
		for _, date := range []time.Time{thursday.AddDate(0, 0, -1), thursday.AddDate(0, 0, 15)} {
			if _, err := r.RateOn(ctx, date); !errors.Is(err, market.ErrNoRate) {
				t.Errorf("rate on %s: %v", date, err)
			}
		}
		return err
	})
	write(func(ctx context.Context) error {
		got, err := r.Quote(ctx, "ABCD3")
		if got == nil || !got.FetchedAt.Equal(quote.FetchedAt) || got.Price != 11 {
			t.Errorf("Quote() = %+v", got)
		}
		if none, err := r.Quote(ctx, "XFUN11"); none != nil || err != nil {
			t.Errorf("no quote: %+v, %v", none, err)
		}
		return err
	})
}

func TestOnlyIngestWritesMarketData(t *testing.T) {
	for _, role := range []string{pgtest.AppRole, pgtest.AdminRole, pgtest.RelayRole} {
		conn := connectAs(t, role)
		for _, query := range []string{
			"INSERT INTO risk_free_rates (date, selic) VALUES ('2020-01-01', 0.1)",
			"UPDATE daily_bars SET close = 1", "DELETE FROM option_prices", "UPDATE options SET kind = 'put'", "INSERT INTO b3_file_sessions (file, date, records, versions) VALUES ('PE', '2026-12-18', 1, 1)", "UPDATE delayed_quotes SET price = 1",
			"UPDATE assets SET name = 'x'", "UPDATE job_runs SET status = 'waiting'",
		} {
			if _, err := conn.Exec(t.Context(), query); err == nil {
				t.Errorf("%s may %s", role, query)
			}
		}
	}
	if _, err := connectAs(t, pgtest.AppRole).Exec(t.Context(), "SELECT 1 FROM job_runs"); err == nil {
		t.Error("the app role can read job runs")
	}
}

// TestHistoryQueueOrder: the history brings the latest closes first, and
// the option files and intraday bars only after all the prices.
func TestHistoryQueueOrder(t *testing.T) {
	resetMarket(t)
	write := asSystem(t, pgtest.IngestRole)
	var r postgres.JobRepository
	now := time.Now().UTC().Truncate(time.Millisecond)
	day := func(n int) time.Time { return calendar.Date(2026, 12, 1).AddDate(0, 0, n) }
	history := func(job jobs.Name, date time.Time) jobs.Run {
		return jobs.NewRun(job, date, jobs.ByHistory, "urn:b3lab:system", now)
	}
	want := []jobs.Run{
		jobs.NewRun(jobs.DailyPrices, day(10), jobs.BySchedule, "urn:b3lab:system", now),
		history(jobs.Rates, day(-30)),
		history(jobs.DailyPrices, day(3)), history(jobs.DailyPrices, day(2)), history(jobs.DailyPrices, day(1)),
		history(jobs.YearlyPrices, calendar.Date(2024, 1, 1)), history(jobs.YearlyPrices, calendar.Date(2023, 1, 1)),
		history(jobs.B3Premiums, day(3)), history(jobs.B3Premiums, day(1)),
		history(jobs.B3PriceReport, day(3)), history(jobs.B3PriceReport, day(1)),
		history(jobs.Intraday, day(3)),
	}
	// Added in an order that favours none of them.
	for _, i := range []int{10, 8, 4, 6, 2, 11, 1, 9, 5, 3, 7, 0} {
		write(func(ctx context.Context) error {
			_, err := r.Add(ctx, want[i])
			return err
		})
	}
	for _, w := range want {
		var got jobs.Run
		write(func(ctx context.Context) (err error) {
			got, _, err = r.Claim(ctx, now, now.Add(-time.Hour))
			return err
		})
		if got.ID != w.ID {
			t.Fatalf("claimed %s of %s, want %s of %s", got.Job, got.ReferenceDate.Format(time.DateOnly), w.Job, w.ReferenceDate.Format(time.DateOnly))
		}
	}
}

func TestJobQueue(t *testing.T) {
	resetMarket(t)
	write := asSystem(t, pgtest.IngestRole)
	var r postgres.JobRepository
	now := time.Now().UTC().Truncate(time.Millisecond)
	run := func(job jobs.Name, date time.Time, trigger jobs.Trigger) jobs.Run {
		return jobs.NewRun(job, date, trigger, "urn:b3lab:system", now)
	}
	old, prices, rates := run(jobs.DailyPrices, thursday, jobs.ByHistory), run(jobs.DailyPrices, friday, jobs.BySchedule), run(jobs.Rates, friday, jobs.ByHand)
	later := run(jobs.Rates, thursday, jobs.BySchedule)
	later.RunAfter = now.Add(time.Hour)
	add := func(want bool, run jobs.Run) {
		t.Helper()
		write(func(ctx context.Context) error {
			added, err := r.Add(ctx, run)
			if added != want {
				t.Errorf("Add(%s %s) = %v", run.Job, run.Trigger, added)
			}
			return err
		})
	}
	for _, run := range []jobs.Run{old, prices, rates, later} {
		add(true, run)
	}
	add(false, run(jobs.DailyPrices, friday, jobs.BySchedule)) // same slot
	add(false, run(jobs.Rates, friday, jobs.ByHand))           // already waiting

	claim := func(at time.Time) (got jobs.Run, found bool) {
		t.Helper()
		write(func(ctx context.Context) (err error) {
			got, found, err = r.Claim(ctx, at, at.Add(-15*time.Minute))
			return err
		})
		return got, found
	}
	for _, want := range []jobs.Run{prices, rates, old} {
		got, found := claim(now)
		if !found || got.ID != want.ID || got.Status != jobs.Running || got.Attempts != 1 || !got.ReferenceDate.Equal(want.ReferenceDate) || got.StartedAt == nil {
			t.Fatalf("Claim() = %+v, %v, want %s of %s", got, found, want.Job, want.ReferenceDate)
		}
	}
	if got, found := claim(now); found {
		t.Errorf("nothing is due, got %+v", got)
	}
	add(false, run(jobs.Rates, friday, jobs.ByHand)) // still running

	// The process that ran these has died.
	if got, found := claim(now.Add(16 * time.Minute)); !found || got.ID != prices.ID || got.Attempts != 2 {
		t.Errorf("taken over = %+v, %v", got, found)
	}
	prices.Attempts = 1
	prices.Succeed(42, now)
	write(func(ctx context.Context) error { return r.Save(ctx, prices) })
	write(func(ctx context.Context) error {
		got, err := r.Latest(ctx, jobs.DailyPrices, uuid.NullUUID{}, 9)
		if len(got) != 2 || got[0].ID != prices.ID || got[0].Status != jobs.Succeeded || got[0].Records == nil || *got[0].Records != 42 {
			t.Errorf("Latest() = %+v", got)
		}
		rest, restErr := r.Latest(ctx, jobs.DailyPrices, uuid.NullUUID{UUID: prices.ID, Valid: true}, 9)
		if len(rest) != 1 || rest[0].ID != old.ID {
			t.Errorf("second page = %+v", rest)
		}
		done, doneErr := r.Done(ctx, jobs.DailyPrices, thursday)
		if len(done) != 1 || !done[0].Equal(friday) {
			t.Errorf("Done() = %v", done)
		}
		later, laterErr := r.Done(ctx, jobs.DailyPrices, friday.AddDate(0, 0, 1))
		if len(later) != 0 {
			t.Errorf("Done() after = %v", later)
		}
		return errors.Join(err, restErr, doneErr, laterErr)
	})

	// A process that stops gives its run back, and the next claims it at once.
	rates.Attempts = 1
	rates.Release(now)
	write(func(ctx context.Context) error { return r.Save(ctx, rates) })
	if got, found := claim(now); !found || got.ID != rates.ID || got.Attempts != 1 {
		t.Errorf("released run = %+v, %v", got, found)
	}
}

// The ingest process reads files from the internet, so it must not reach
// anything that belongs to a customer.
func TestIngestHasNoOtherAccess(t *testing.T) {
	resetMarket(t)
	owner := pgtest.ConnectAsAdmin(t)
	exec(t, owner, "DELETE FROM system_configs")
	exec(t, owner, `INSERT INTO system_configs (key, tenant_id, value, secret) VALUES
		('jobs.rates_time', $1, '"08:00"', NULL), ('google.client_secret', $1, NULL, 'sealed')`, settings.SystemTenant)
	defer exec(t, owner, "DELETE FROM system_configs")

	asSystem(t, pgtest.IngestRole)(func(ctx context.Context) error {
		values, err := postgres.NewSettingsRepository(nil).All(ctx)
		if len(values) != 1 || values["jobs.rates_time"] != "08:00" {
			t.Errorf("settings = %v", values)
		}
		return err
	})

	conn := connectAs(t, pgtest.IngestRole)
	for _, query := range []string{
		"SELECT 1 FROM users", "SELECT 1 FROM sessions", "SELECT 1 FROM tenants", "SELECT 1 FROM domain_events", "SELECT 1 FROM outbox",
		"SELECT * FROM find_login_by_email('a@example.com')", "DELETE FROM job_runs", "DELETE FROM assets",
		`INSERT INTO domain_events (tenant_id) VALUES ('11111111-1111-1111-1111-111111111111')`,
		"UPDATE system_configs SET value = '1'",
	} {
		if _, err := conn.Exec(t.Context(), query); err == nil {
			t.Errorf("ingest may %s", query)
		}
	}
}

func TestEveryJobCanBeQueued(t *testing.T) {
	resetMarket(t)
	write := asSystem(t, pgtest.IngestRole)
	var r postgres.JobRepository
	for _, d := range jobs.Definitions() {
		write(func(ctx context.Context) error {
			_, err := r.Add(ctx, jobs.NewRun(d.Name, friday, jobs.ByHand, "urn:b3lab:system", time.Now().UTC()))
			if err != nil {
				t.Errorf("%s: %v", d.Name, err)
			}
			return nil
		})
	}
}

func TestAssetOrders(t *testing.T) {
	resetMarket(t)
	write, read := asSystem(t, pgtest.IngestRole), asSystem(t, pgtest.AppRole)
	var r postgres.MarketRepository
	day := func(date time.Time, closes map[string]float64, volumes map[string]float64) market.Day {
		d := market.Day{Date: date}
		for _, ticker := range []string{"AAAA3", "BBBB3", "CCCC3", "OLDD3"} {
			c, ok := closes[ticker]
			if !ok {
				continue
			}
			d.Assets = append(d.Assets, market.AssetBar{Asset: market.Asset{Ticker: ticker, ISIN: "BR" + ticker, Name: ticker, Class: "ON", Kind: market.Stock},
				Bar: chart.Bar{Date: date, Open: c, High: c, Low: c, Close: c, Volume: volumes[ticker]}, Average: c, Trades: 1, Quantity: 1})
		}
		return d
	}
	wednesday := thursday.AddDate(0, 0, -1)
	write(func(ctx context.Context) error {
		return errors.Join(
			// OLDD3 was traded only on Wednesday, so it is not in the orders of the last session.
			r.SaveDay(ctx, day(wednesday, map[string]float64{"AAAA3": 9, "BBBB3": 10, "CCCC3": 10, "OLDD3": 5}, map[string]float64{"OLDD3": 1e9})),
			r.SaveDay(ctx, day(thursday, map[string]float64{"AAAA3": 10, "BBBB3": 10, "CCCC3": 10}, nil)),
			r.SaveDay(ctx, day(friday, map[string]float64{"AAAA3": 11, "BBBB3": 9, "CCCC3": 10},
				map[string]float64{"AAAA3": 100, "BBBB3": 300, "CCCC3": 200})))
	})
	tickers := func(assets []market.AssetBar) []string {
		var out []string
		for _, a := range assets {
			out = append(out, a.Ticker)
		}
		return out
	}
	read(func(ctx context.Context) error {
		for _, tt := range []struct {
			filter market.AssetFilter
			want   []string
		}{
			{market.AssetFilter{Limit: 9}, []string{"AAAA3", "BBBB3", "CCCC3", "OLDD3"}},
			{market.AssetFilter{Limit: 9, Order: market.ByTurnover}, []string{"BBBB3", "CCCC3", "AAAA3"}},
			{market.AssetFilter{Limit: 2, Order: market.ByTurnover, Offset: 1}, []string{"CCCC3", "AAAA3"}},
			{market.AssetFilter{Limit: 9, Order: market.ByGain}, []string{"AAAA3", "CCCC3", "BBBB3"}},
			{market.AssetFilter{Limit: 9, Order: market.ByLoss}, []string{"BBBB3", "CCCC3", "AAAA3"}},
			{market.AssetFilter{Limit: 9, Order: market.ByTurnover, Search: "cc"}, []string{"CCCC3"}},
		} {
			got, err := r.Assets(ctx, tt.filter)
			if err != nil || !slices.Equal(tickers(got), tt.want) {
				t.Errorf("Assets(%+v) = %v, %v, want %v", tt.filter, tickers(got), err, tt.want)
			}
		}
		got, err := r.Assets(ctx, market.AssetFilter{Limit: 1, Order: market.ByGain})
		if len(got) != 1 || got[0].Change == nil || math.Abs(*got[0].Change-0.1) > 1e-12 || !slices.Equal(got[0].Closes, []float64{9, 10, 11}) {
			t.Errorf("AAAA3 = %+v", got)
		}
		return err
	})
}

// TestMovesOnResults: each release moves the share from the close of the
// session before it to the close of the session after it, whether the
// results came out before the open or after the close.
func TestMovesOnResults(t *testing.T) {
	resetMarket(t)
	admin := pgtest.ConnectAsAdmin(t)
	exec(t, admin, "TRUNCATE companies, company_tickers, company_releases CASCADE")
	exec(t, admin, `INSERT INTO assets (ticker, isin, name, class, kind) VALUES ('ABCD4', 'BRABCD', 'ABCD', 'PN', 'stock'), ('ZZZZ4', 'BRZZZZ', 'Z', 'PN', 'stock')`)
	exec(t, admin, `INSERT INTO companies (cnpj, cvm_code, name, sector, activity) VALUES ('11.111.111/0001-11', '1', 'ABCD', '', '')`)
	exec(t, admin, `INSERT INTO company_tickers (ticker, cnpj, class) VALUES ('ABCD4', '11.111.111/0001-11', 'PN')`)
	bars := `INSERT INTO daily_bars (ticker, date, open, high, low, close, average, trades, quantity, volume) VALUES
		('ABCD4', '2026-08-04', 1, 1, 1, 10, 1, 1, 1, 1), ('ABCD4', '2026-08-05', 1, 1, 1, 10.5, 1, 1, 1, 1),
		('ABCD4', '2026-08-06', 1, 1, 1, 11, 1, 1, 1, 1),
		('ABCD4', '2026-11-03', 1, 1, 1, 20, 1, 1, 1, 1), ('ABCD4', '2026-11-05', 1, 1, 1, 19, 1, 1, 1, 1),
		('ABCD4', '2026-12-17', 1, 1, 1, 30, 1, 1, 1, 1), ('ABCD4', '2026-12-18', 1, 1, 1, 30, 1, 1, 1, 1),
		('ZZZZ4', '2026-08-04', 1, 1, 1, 10, 1, 1, 1, 1), ('ZZZZ4', '2026-08-06', 1, 1, 1, 50, 1, 1, 1, 1)`
	exec(t, admin, bars)
	// The third release is the day asked for: its session after is not known.
	exec(t, admin, `INSERT INTO company_releases (cnpj, period_end, received_on) VALUES
		('11.111.111/0001-11', '2026-06-30', '2026-08-05'), ('11.111.111/0001-11', '2026-09-30', '2026-11-04'),
		('11.111.111/0001-11', '2026-11-30', '2026-12-18')`)
	var moves []float64
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) (err error) {
		moves, err = postgres.MarketRepository{}.MovesOnResults(ctx, "ABCD4", friday, 8)
		return err
	})
	slices.Sort(moves)
	if want := []float64{0.05, 0.1}; len(moves) != 2 || math.Abs(moves[0]-want[0]) > 1e-12 || math.Abs(moves[1]-want[1]) > 1e-12 {
		t.Errorf("moves = %v, want %v", moves, want)
	}
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) (err error) {
		moves, err = postgres.MarketRepository{}.MovesOnResults(ctx, "ABCD4", friday, 1)
		return err
	})
	if len(moves) != 1 || math.Abs(moves[0]-0.05) > 1e-12 {
		t.Errorf("the last one = %v, want [0.05]", moves)
	}
}
