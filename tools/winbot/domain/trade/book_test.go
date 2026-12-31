package trade_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

func dayOf(t time.Time) string { return t.Format(time.DateOnly) }

// booked is a trade of a slot opened at open minutes past t0 and closed at
// closed minutes, risking risk for net.
func booked(id string, open, closed int, risk_, net risk.Money) trade.Trade {
	p := trade.Position{ID: id, OpenedAt: t0.Add(time.Duration(open) * time.Minute)}
	p.Plan.Risk = risk_
	return trade.Trade{Position: p, ClosedAt: t0.Add(time.Duration(closed) * time.Minute), Net: net}
}

func ids(trades []trade.Trade) []string {
	out := make([]string, len(trades))
	for i, t := range trades {
		out[i] = t.ID
	}
	return out
}

func same(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTheBookKeepsTheSlotsOpenAtOnceInTheOrderTheyClose(t *testing.T) {
	orb := []trade.Trade{booked("orb", 0, 60, 10000, 20000)}
	trend := []trade.Trade{booked("trend", 10, 30, 10000, -5000)}
	got := trade.Book([][]trade.Trade{orb, trend}, 100000, dayOf)
	if want := []string{"trend", "orb"}; !same(ids(got), want) {
		t.Fatalf("book %v, want %v", ids(got), want)
	}
}

func TestTheSharedDailyLossStopsEverySlot(t *testing.T) {
	orb := []trade.Trade{booked("orb", 0, 20, 10000, -30000), booked("orb-2", 120, 130, 10000, 5000)}
	trend := []trade.Trade{booked("trend", 10, 30, 10000, -30000), booked("trend-2", 40, 50, 10000, 9000)}
	got := trade.Book([][]trade.Trade{orb, trend}, 60000, dayOf)
	if want := []string{"orb", "trend"}; !same(ids(got), want) {
		t.Fatalf("book %v, want %v: the day lost the limit at the close of trend", ids(got), want)
	}
}

func TestTheBookSkipsATradeRiskingMoreThanTheDayHasLeft(t *testing.T) {
	orb := []trade.Trade{booked("orb", 0, 20, 10000, -40000)}
	trend := []trade.Trade{booked("trend", 30, 40, 30000, 9000), booked("trend-small", 50, 60, 20000, 1000)}
	got := trade.Book([][]trade.Trade{orb, trend}, 60000, dayOf)
	if want := []string{"orb", "trend-small"}; !same(ids(got), want) {
		t.Fatalf("book %v, want %v: 20000 was left of the day", ids(got), want)
	}
}

func TestTheSharedDailyLossLastsOneDay(t *testing.T) {
	orb := []trade.Trade{booked("orb", 0, 20, 10000, -60000), booked("orb-tomorrow", 24*60, 24*60+20, 10000, 5000)}
	trend := []trade.Trade{booked("trend", 30, 40, 10000, 9000)}
	got := trade.Book([][]trade.Trade{orb, trend}, 60000, dayOf)
	if want := []string{"orb", "orb-tomorrow"}; !same(ids(got), want) {
		t.Fatalf("book %v, want %v", ids(got), want)
	}
}
