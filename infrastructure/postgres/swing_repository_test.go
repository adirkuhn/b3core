package postgres_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/swing"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestSwingReadingsAreReplacedAndListed(t *testing.T) {
	resetSignals(t)
	exec(t, pgtest.ConnectAsAdmin(t), "TRUNCATE swing_readings")
	tradedDays(t, thursday, friday)
	var r postgres.SwingRepository
	write, read := asSystem(t, pgtest.IngestRole), asSystem(t, pgtest.AppRole)
	idea := swing.Idea{Plan: swing.Plan{Setup: swing.Trend, Direction: chart.Bullish, Date: friday, Entry: 12.01, Stop: 11, Target: 14.1, Projected: true},
		ValidUntil: friday.AddDate(0, 0, 5), Odds: swing.Odds{Rate: new(0.45), Average: new(0.2), Cases: 210, OwnCases: 4, OwnWins: 2, ToTarget: 7},
		Signs: []swing.Sign{{Name: swing.SignRSI, Agrees: true, Value: 58, Limit: 50}}}
	missing := swing.Missing{Cause: swing.Losing, Setup: swing.Reversal, Direction: chart.Bearish, Average: new(-0.1)}
	readings := []swing.Reading{{Ticker: "ABCD3", Session: friday, Close: 11, Ideas: []swing.Idea{idea}},
		{Ticker: "EFGH3", Session: friday, Close: 21, Missing: &missing},
		{Ticker: "XFUN11", Session: friday, Close: 11, Missing: &swing.Missing{Cause: swing.NoSetup, Reason: chart.MidRange, Trigger: new(12.5)}}}
	write(func(ctx context.Context) error {
		traded, err := r.Traded(ctx, friday)
		if !slices.Equal(traded, []string{"ABCD3", "EFGH3", "XFUN11"}) {
			t.Errorf("traded = %v, want no index", traded)
		}
		return err
	})
	for range 2 { // a scan that runs again replaces its readings
		write(func(ctx context.Context) error {
			if ok, err := r.Replace(ctx, friday, readings); err != nil || !ok {
				t.Errorf("Replace() = %v, %v", ok, err)
			}
			return nil
		})
	}
	write(func(ctx context.Context) error {
		if ok, err := r.Replace(ctx, thursday, nil); err != nil || ok {
			t.Errorf("an older session replaced the readings: %v, %v", ok, err)
		}
		return nil
	})
	read(func(ctx context.Context) error {
		got, err := r.List(ctx, []string{"XFUN11"}, 1)
		if err != nil {
			return err
		}
		// ABCD3 trades the most of the stocks, and the fund is asked for.
		if len(got) != 2 || got[0].Ticker != "ABCD3" || !got[0].Top || got[0].Name != "ABCD ON" || got[0].Liquidity != 5e6 || got[1].Top {
			t.Fatalf("List() = %+v", got)
		}
		if i := got[0].Ideas[0]; !i.Date.Equal(friday) || !i.ValidUntil.Equal(idea.ValidUntil) || !reflect.DeepEqual(i.Odds, idea.Odds) ||
			!reflect.DeepEqual(i.Signs, idea.Signs) || i.Entry != 12.01 || !i.Projected || got[0].Missing != nil {
			t.Errorf("idea = %+v", i)
		}
		if m := got[1].Missing; m == nil || m.Cause != swing.NoSetup || m.Reason != chart.MidRange || *m.Trigger != 12.5 {
			t.Errorf("missing = %+v", m)
		}
		all, err := r.List(ctx, nil, 5)
		if len(all) != 2 || all[1].Missing.Setup != swing.Reversal || *all[1].Missing.Average != -0.1 {
			t.Errorf("the most traded = %+v", all)
		}
		return err
	})
}
