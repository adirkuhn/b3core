package market_test

import (
	"context"
	"errors"
	"testing"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
)

type listedSignals struct {
	scanned
	asked chart.SignalFilter
}

func (l *listedSignals) List(_ context.Context, f chart.SignalFilter) ([]chart.ListedSignal, int, error) {
	if !l.inTx {
		return nil, 0, errors.New("outside a transaction")
	}
	l.asked = f
	return []chart.ListedSignal{{Name: "PETROBRAS PN"}}, 1, nil
}

// The list covers the ten sessions up to today, which the latest session can
// still confirm.
func TestBrowseSignalsCoversTheLastTenSessions(t *testing.T) {
	l := &listedSignals{}
	uc := app.NewBrowseSignals(l, l, l)
	got, total, err := uc.List(t.Context(), chart.SignalFilter{Direction: chart.Bullish, Limit: 20})
	if err != nil || total != 1 || len(got) != 1 {
		t.Fatalf("List() = %+v, %d, %v", got, total, err)
	}
	// The world clock says Tuesday 22 December 2026; ten sessions before is the 8th.
	if want := calendar.Date(2026, 12, 8); !l.asked.Since.Equal(want) || l.asked.Direction != chart.Bullish || l.asked.Limit != 20 {
		t.Errorf("asked %+v, want since %v", l.asked, want)
	}
}
