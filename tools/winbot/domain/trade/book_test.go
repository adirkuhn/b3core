package trade_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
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
	got := trade.Book([][]trade.Trade{orb, trend}, 100000, 0, 0, dayOf)
	if want := []string{"trend", "orb"}; !same(ids(got), want) {
		t.Fatalf("book %v, want %v", ids(got), want)
	}
}

func TestTheSharedDailyLossStopsEverySlot(t *testing.T) {
	orb := []trade.Trade{booked("orb", 0, 20, 10000, -30000), booked("orb-2", 120, 130, 10000, 5000)}
	trend := []trade.Trade{booked("trend", 10, 30, 10000, -30000), booked("trend-2", 40, 50, 10000, 9000)}
	got := trade.Book([][]trade.Trade{orb, trend}, 60000, 0, 0, dayOf)
	if want := []string{"orb", "trend"}; !same(ids(got), want) {
		t.Fatalf("book %v, want %v: the day lost the limit at the close of trend", ids(got), want)
	}
}

func TestTheBookSkipsATradeRiskingMoreThanTheDayHasLeft(t *testing.T) {
	orb := []trade.Trade{booked("orb", 0, 20, 10000, -40000)}
	trend := []trade.Trade{booked("trend", 30, 40, 30000, 9000), booked("trend-small", 50, 60, 20000, 1000)}
	got := trade.Book([][]trade.Trade{orb, trend}, 60000, 0, 0, dayOf)
	if want := []string{"orb", "trend-small"}; !same(ids(got), want) {
		t.Fatalf("book %v, want %v: 20000 was left of the day", ids(got), want)
	}
}

func TestTheSharedDailyLossLastsOneDay(t *testing.T) {
	orb := []trade.Trade{booked("orb", 0, 20, 10000, -60000), booked("orb-tomorrow", 24*60, 24*60+20, 10000, 5000)}
	trend := []trade.Trade{booked("trend", 30, 40, 10000, 9000)}
	got := trade.Book([][]trade.Trade{orb, trend}, 60000, 0, 0, dayOf)
	if want := []string{"orb", "orb-tomorrow"}; !same(ids(got), want) {
		t.Fatalf("book %v, want %v", ids(got), want)
	}
}

// pyramided is a long trade of a slot in at 130000, 1 contract, with adds at
// the minutes given, closed at 130300 for its net with them.
func pyramided(id string, open, closed int, adds ...int) trade.Trade {
	tr := booked(id, open, closed, 10000, 0)
	tr.Plan.Side, tr.Plan.Entry, tr.Plan.Contracts, tr.Exit = 1, 130000, 1, 130300
	for i, m := range adds {
		tr.Position = tr.Position.Add(130100+100*market.Points(i), t0.Add(time.Duration(m)*time.Minute))
	}
	tr.Net = tr.Position.Close(tr.ClosedAt, tr.Exit, trade.ExitTrail, 0).Net
	return tr
}

func TestTheBookHoldsNoMoreContractsThanItsLimit(t *testing.T) {
	orb := []trade.Trade{pyramided("orb", 0, 120, 10)}        // 2 contracts from minute 10
	ib := []trade.Trade{pyramided("ib", 30, 100, 40, 50)}     // 4 with its add of minute 40, 5 with the next
	late := []trade.Trade{pyramided("late", 60, 90)}          // 5 open with it, skipped
	after := []trade.Trade{pyramided("after", 130, 140, 135)} // the others closed
	got := trade.Book([][]trade.Trade{orb, ib, late, after}, 1000000, 4, 0, dayOf)
	if want := []string{"ib", "orb", "after"}; !same(ids(got), want) {
		t.Fatalf("book %v, want %v", ids(got), want)
	}
	byID := map[string]trade.Trade{}
	for _, tr := range got {
		byID[tr.ID] = tr
	}
	if n := len(byID["ib"].Adds); n != 1 {
		t.Errorf("ib kept %d adds, want 1: the second would hold 5 contracts", n)
	}
	// Without its add at 130200 the ib made 300 points and 200, not 100 more.
	if got, want := byID["ib"].Net, risk.Money((300+200)*20); got != want {
		t.Errorf("ib net = %s, want %s", got, want)
	}
	if len(byID["orb"].Adds) != 1 || len(byID["after"].Adds) != 1 {
		t.Errorf("adds orb %d after %d, want 1 and 1", len(byID["orb"].Adds), len(byID["after"].Adds))
	}
	if got := trade.Book([][]trade.Trade{orb, ib, late, after}, 1000000, 0, 0, dayOf); len(got) != 4 {
		t.Errorf("no limit kept %d trades, want 4", len(got))
	}
}

func TestTheBookKeepsATradeClosedTheMomentItOpened(t *testing.T) {
	got := trade.Book([][]trade.Trade{{booked("gap", 10, 10, 10000, -10000)}}, 100000, 4, 0, dayOf)
	if want := []string{"gap"}; !same(ids(got), want) {
		t.Fatalf("book %v, want %v", ids(got), want)
	}
}
