package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func resetSignals(t *testing.T) {
	t.Helper()
	resetMarket(t)
	exec(t, pgtest.ConnectAsAdmin(t), "TRUNCATE chart_signals")
}

// tradedDays stores sessions of two stocks and a fund; ABCD3 trades five
// times more than EFGH3 and ten times more than the fund.
func tradedDays(t *testing.T, dates ...time.Time) {
	t.Helper()
	asSystem(t, pgtest.IngestRole)(func(ctx context.Context) error {
		for _, date := range dates {
			day := market.Day{Date: date, Assets: []market.AssetBar{
				{Asset: market.Asset{Ticker: "ABCD3", ISIN: "BRABCD3", Name: "ABCD ON", Class: "ON", Kind: market.Stock},
					Bar: chart.Bar{Date: date, Open: 10, High: 12, Low: 9, Close: 11, Volume: 5e6}},
				{Asset: market.Asset{Ticker: "EFGH3", ISIN: "BREFGH3", Name: "EFGH ON", Class: "ON", Kind: market.Stock},
					Bar: chart.Bar{Date: date, Open: 20, High: 22, Low: 19, Close: 21, Volume: 1e6}},
				{Asset: market.Asset{Ticker: "XFUN11", ISIN: "BRXFUN11", Name: "XFUN", Class: "CI", Kind: market.Fund},
					Bar: chart.Bar{Date: date, Open: 10, High: 12, Low: 9, Close: 11, Volume: 5e5}},
				{Asset: market.Asset{Ticker: "IBOV11", ISIN: "BRIBOV11", Name: "IBOVESPA", Class: "", Kind: market.Index},
					Bar: chart.Bar{Date: date, Open: 10, High: 12, Low: 9, Close: 11, Volume: 5e9}},
			}}
			if err := (postgres.MarketRepository{}).SaveDay(ctx, day); err != nil {
				return err
			}
		}
		return nil
	})
}

func TestLiquidSharesOfASession(t *testing.T) {
	resetSignals(t)
	tradedDays(t, thursday, friday)
	var r postgres.SignalRepository
	asSystem(t, pgtest.IngestRole)(func(ctx context.Context) error {
		// Only stocks are scanned: the fund is left out however much it trades.
		for minimum, want := range map[float64][]string{2e6: {"ABCD3"}, 1e5: {"ABCD3", "EFGH3"}, 1e7: nil} {
			got, err := r.Liquid(ctx, friday, 21, minimum)
			if err != nil {
				return err
			}
			if !slices.Equal(got, want) {
				t.Errorf("Liquid(%v) = %v, want %v", minimum, got, want)
			}
		}
		got, err := r.Liquid(ctx, friday.AddDate(0, 0, 3), 21, 1)
		if len(got) != 0 {
			t.Errorf("a session without prices: %v", got)
		}
		return err
	})
}

func TestSignalRepositoryTellsWhatChanged(t *testing.T) {
	resetSignals(t)
	tradedDays(t, thursday, friday)
	var r postgres.SignalRepository
	level := 12.5
	pending := chart.Signal{Ticker: "ABCD3", Setup: chart.Setup{Name: chart.RSIEarlyBreakout, Direction: chart.Bullish, Date: thursday,
		Level: &level, Status: chart.SetupPending,
		Line: &chart.Line{From: chart.Point{Date: thursday.AddDate(0, 0, -20), Price: 70}, To: chart.Point{Date: thursday, Price: 52}}}}
	bearish := chart.Signal{Ticker: "EFGH3", Setup: chart.Setup{Name: chart.RSIEarlyBreakout, Direction: chart.Bearish, Date: friday,
		Level: &level, Status: chart.SetupPending}}
	write := asSystem(t, pgtest.IngestRole)
	write(func(ctx context.Context) error {
		saved, err := r.Save(ctx, []chart.Signal{pending, bearish})
		if len(saved) != 2 || !saved[0].New || !saved[1].New {
			t.Errorf("first save = %+v", saved)
		}
		return err
	})
	confirmed := pending
	confirmed.Setup.Status, confirmed.Setup.ConfirmedOn = chart.SetupConfirmed, &friday
	write(func(ctx context.Context) error {
		saved, err := r.Save(ctx, []chart.Signal{confirmed, bearish})
		if len(saved) != 1 || saved[0].New || saved[0].Ticker != "ABCD3" || saved[0].Setup.Status != chart.SetupConfirmed {
			t.Errorf("second save = %+v", saved)
		}
		return err
	})
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) error {
		got, total, err := r.List(ctx, chart.SignalFilter{Since: thursday, Limit: 10})
		if err != nil {
			return err
		}
		if total != 2 || len(got) != 2 || got[0].Ticker != "EFGH3" || got[1].Name != "ABCD ON" || got[1].Close != 11 ||
			got[1].Liquidity != 5e6 || got[1].Setup.ConfirmedOn == nil || !got[1].Setup.ConfirmedOn.Equal(friday) ||
			got[1].Setup.Line == nil || got[1].Setup.Line.From.Price != 70 || !got[1].Setup.Line.To.Date.Equal(thursday) ||
			got[0].Setup.Line != nil || *got[0].Setup.Level != level {
			t.Errorf("List() = %d %+v", total, got)
		}
		for name, f := range map[string]chart.SignalFilter{
			"bullish":   {Since: thursday, Direction: chart.Bullish, Limit: 10},
			"confirmed": {Since: thursday, Status: chart.SetupConfirmed, Limit: 10},
			"setup":     {Since: thursday, Setup: chart.RSIEarlyBreakout, Direction: chart.Bullish, Limit: 10},
			"since":     {Since: friday, Direction: chart.Bearish, Limit: 10},
		} {
			got, total, err := r.List(ctx, f)
			if err != nil || total != 1 || len(got) != 1 {
				t.Errorf("%s: %d %+v %v", name, total, got, err)
			}
		}
		page, total, err := r.List(ctx, chart.SignalFilter{Since: thursday, Limit: 1, Offset: 1})
		if total != 2 || len(page) != 1 || page[0].Ticker != "ABCD3" {
			t.Errorf("page = %d %+v", total, page)
		}
		return err
	})
	if _, err := connectAs(t, pgtest.AppRole).Exec(t.Context(), "UPDATE chart_signals SET level = 1"); err == nil {
		t.Error("the app role may change signals")
	}
}

// A re-entry in a Bollinger band has no level to confirm.
func TestSignalsWithoutALevel(t *testing.T) {
	resetSignals(t)
	tradedDays(t, thursday, friday)
	var r postgres.SignalRepository
	reentry := chart.Signal{Ticker: "ABCD3", Setup: chart.Setup{Name: chart.BollingerReentry, Direction: chart.Bearish, Date: friday}}
	asSystem(t, pgtest.IngestRole)(func(ctx context.Context) error {
		saved, err := r.Save(ctx, []chart.Signal{reentry})
		if len(saved) != 1 || !saved[0].New || saved[0].Setup.Level != nil || saved[0].Setup.Status != "" {
			t.Errorf("Save() = %+v", saved)
		}
		return err
	})
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) error {
		got, _, err := r.List(ctx, chart.SignalFilter{Since: thursday, Setup: chart.BollingerReentry, Limit: 10})
		if len(got) != 1 || got[0].Setup.Level != nil || got[0].Setup.Status != "" {
			t.Errorf("List() = %+v", got)
		}
		return err
	})
	for _, bad := range []string{
		"INSERT INTO chart_signals (ticker, setup, direction, date, status) VALUES ('ABCD3', 'rsi_divergence', 'bullish', '2026-12-18', 'pending')",
		"INSERT INTO chart_signals (ticker, setup, direction, date, level, status) VALUES ('ABCD3', 'bollinger_reentry', 'bullish', '2026-12-17', 3, 'pending')",
	} {
		if _, err := connectAs(t, pgtest.IngestRole).Exec(t.Context(), bad); err == nil {
			t.Errorf("accepted: %s", bad)
		}
	}
}

// The watchlists read what a session found or confirmed for some shares.
func TestSignalsOfASession(t *testing.T) {
	resetSignals(t)
	tradedDays(t, thursday, friday)
	var r postgres.SignalRepository
	level := 12.5
	found := chart.Signal{Ticker: "ABCD3", Setup: chart.Setup{Name: chart.RSIDivergence, Direction: chart.Bearish, Date: friday,
		Level: &level, Status: chart.SetupPending}}
	confirmed := chart.Signal{Ticker: "ABCD3", Setup: chart.Setup{Name: chart.RSIEarlyBreakout, Direction: chart.Bullish, Date: thursday,
		Level: &level, Status: chart.SetupConfirmed, ConfirmedOn: &friday}}
	older := chart.Signal{Ticker: "ABCD3", Setup: chart.Setup{Name: chart.BollingerReentry, Direction: chart.Bullish, Date: thursday}}
	other := chart.Signal{Ticker: "XFUN11", Setup: chart.Setup{Name: chart.BollingerReentry, Direction: chart.Bullish, Date: friday}}
	asSystem(t, pgtest.IngestRole)(func(ctx context.Context) error {
		_, err := r.Save(ctx, []chart.Signal{found, confirmed, older, other})
		return err
	})
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) error {
		got, err := r.Session(ctx, friday, []string{"ABCD3"})
		if err != nil || len(got) != 2 || got[0].Setup.Name != chart.RSIDivergence || got[1].Setup.Name != chart.RSIEarlyBreakout ||
			got[1].Setup.ConfirmedOn == nil {
			t.Errorf("Session() = %+v, %v", got, err)
		}
		return err
	})
}

func TestFalseBreakoutsAreStored(t *testing.T) {
	resetSignals(t)
	tradedDays(t, thursday, friday)
	var r postgres.SignalRepository
	top := chart.Signal{Ticker: "ABCD3", Setup: chart.Setup{Name: chart.FalseBreakout, Direction: chart.Bearish, Date: friday,
		Level: new(9.5), Status: chart.SetupPending}}
	asSystem(t, pgtest.IngestRole)(func(ctx context.Context) error {
		saved, err := r.Save(ctx, []chart.Signal{top})
		if len(saved) != 1 || !saved[0].New || *saved[0].Setup.Level != 9.5 {
			t.Errorf("Save() = %+v", saved)
		}
		return err
	})
}

func TestTheListShowsOnlyTheMostTradedStocksAndTheWatchedOnesFirst(t *testing.T) {
	resetSignals(t)
	tradedDays(t, thursday, friday)
	var r postgres.SignalRepository
	level := 12.5
	signal := func(ticker string, date time.Time) chart.Signal {
		return chart.Signal{Ticker: ticker, Setup: chart.Setup{Name: chart.RSIEarlyBreakout, Direction: chart.Bullish, Date: date,
			Level: &level, Status: chart.SetupPending}}
	}
	asSystem(t, pgtest.IngestRole)(func(ctx context.Context) error {
		_, err := r.Save(ctx, []chart.Signal{signal("ABCD3", friday), signal("EFGH3", thursday), signal("XFUN11", friday)})
		return err
	})
	asSystem(t, pgtest.AppRole)(func(ctx context.Context) error {
		for name, tt := range map[string]struct {
			f    chart.SignalFilter
			want []string
		}{
			"every stock, no fund": {chart.SignalFilter{Since: thursday, Limit: 10}, []string{"ABCD3", "EFGH3"}},
			"the most traded":      {chart.SignalFilter{Since: thursday, Limit: 10, Top: 1}, []string{"ABCD3"}},
			"and the watched first": {chart.SignalFilter{Since: thursday, Limit: 10, Top: 1, First: []string{"EFGH3", "XFUN11"}},
				[]string{"EFGH3", "ABCD3"}},
		} {
			got, total, err := r.List(ctx, tt.f)
			if err != nil {
				return err
			}
			var tickers []string
			for _, s := range got {
				tickers = append(tickers, s.Ticker)
				if s.Watched != slices.Contains(tt.f.First, s.Ticker) {
					t.Errorf("%s: %s watched = %v", name, s.Ticker, s.Watched)
				}
			}
			if !slices.Equal(tickers, tt.want) || total != len(tt.want) {
				t.Errorf("%s: List() = %v (%d), want %v", name, tickers, total, tt.want)
			}
		}
		return nil
	})
}
