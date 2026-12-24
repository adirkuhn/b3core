package journal_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/strategy"
)

var rules = journal.CheckRules{RollExtrinsic: 0.30, RollReduction: 0.10, MeshStep: 0.03}

func never(alerts.Kind, string) bool { return false }

func marked(day time.Time, sold, bought float64) map[journal.Contract]journal.Mark {
	return map[journal.Contract]journal.Mark{
		{Ticker: "ABCDM300", Expiry: expiry}: {Price: price(sold), Day: day},
		{Ticker: "ABCDM280", Expiry: expiry}: {Price: price(bought), Day: day},
	}
}

func TestACreditSpreadNeedsAStopAndNoManaging(t *testing.T) {
	trade := openSpread(t)
	now := time.Now()
	if err := trade.SetPlan(journal.PlanInput{TakeProfit: new(50.0)}, 31, now); !errors.Is(err, journal.ErrStopRequired) {
		t.Errorf("no stop: %v", err)
	}
	if err := trade.SetPlan(journal.PlanInput{StopLoss: new(60.0), ManageAt: new(29.0)}, 31, now); !errors.Is(err, journal.ErrNoManage) {
		t.Errorf("managed: %v", err)
	}
	for _, bad := range []journal.PlanInput{{StopLoss: new(-1.0)}, {StopLoss: new(math.NaN())}, {StopLoss: new(1e13)}} {
		if err := trade.SetPlan(bad, 31, now); !errors.Is(err, journal.ErrInvalidPlan) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if err := trade.SetPlan(journal.PlanInput{StopLoss: new(60.0)}, 31, now); err != nil || *trade.Plan.StopLoss != 60 ||
		!trade.Plan.UpdatedAt.Equal(now) {
		t.Errorf("SetPlan() = %v, plan %+v", err, trade.Plan)
	}
	itm := openSpread(t)
	itm.Structure = strategy.ITMGut
	if err := itm.SetPlan(journal.PlanInput{StopLoss: new(60.0)}, 31, now); err != nil || itm.SetPlan(journal.PlanInput{}, 31, now) != nil || itm.Plan != nil {
		t.Errorf("an empty plan removes it: %+v", itm.Plan)
	}
	trade.Exit = &journal.Exit{Price: 0, Day: monday, Reason: journal.Manual}
	if err := trade.SetPlan(journal.PlanInput{StopLoss: new(60.0)}, 31, now); !errors.Is(err, journal.ErrClosed) {
		t.Errorf("closed: %v", err)
	}
}

func TestThePlanTellsTheStopAndTheTarget(t *testing.T) {
	trade := openSpread(t)
	if err := trade.SetPlan(journal.PlanInput{StopLoss: new(60.0), TakeProfit: new(50.0)}, 31, time.Now()); err != nil {
		t.Fatal(err)
	}
	// Sold at 1.25 and bought at 0.45, 100 of each: at 2.00 and 0.60 it loses 60.
	session := journal.Session{Date: tuesday, Bar: chart.Bar{Date: tuesday, Close: 29.5, Low: 29.2, High: 30}, Marks: marked(tuesday, 2, 0.6)}
	got := trade.Check(session, rules, never)
	if len(got) != 1 || got[0].Kind != alerts.StopReached || *got[0].Price != -60 || *got[0].Level != 60 || got[0].TradeID != trade.ID ||
		got[0].Ticker != "ABCD4" || got[0].Structure != "bull_put_spread" || got[0].UserID != trade.UserID {
		t.Errorf("stop: %+v", got)
	}
	session.Marks = marked(tuesday, 0.5, 0.2) // gains 50
	if got := trade.Check(session, rules, never); len(got) != 1 || got[0].Kind != alerts.TargetReached || *got[0].Price != 50 {
		t.Errorf("target: %+v", got)
	}
	if got := trade.Check(session, rules, func(alerts.Kind, string) bool { return true }); len(got) != 0 {
		t.Errorf("told before: %+v", got)
	}
	session.Marks = marked(monday, 0.5, 0.2) // not of the session
	if got := trade.Check(session, rules, never); len(got) != 0 {
		t.Errorf("old marks: %+v", got)
	}
}

func TestThePlanTellsThePointToManage(t *testing.T) {
	s := spread()
	s.Key.Structure, s.Idea.Structure = strategy.ITMGut, strategy.ITMGut
	trade, err := journal.OpenTrade(s, journal.Entry{Quantity: 1, Price: -1, Day: monday}, monday, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Set at a close of 31: the point is below, so the low tells it.
	if err := trade.SetPlan(journal.PlanInput{ManageAt: new(29.0)}, 31, time.Now()); err != nil {
		t.Fatal(err)
	}
	session := journal.Session{Date: tuesday, Bar: chart.Bar{Date: tuesday, Close: 29.4, Low: 28.9, High: 31}}
	got := trade.Check(session, rules, never)
	if len(got) != 1 || got[0].Kind != alerts.ManagePoint || *got[0].Level != 29 || *got[0].Price != 29.4 {
		t.Errorf("manage: %+v", got)
	}
	session.Bar.Low = 29.1
	if got := trade.Check(session, rules, never); len(got) != 0 {
		t.Errorf("short of the point: %+v", got)
	}
}

func TestAnOptionSoldInTheMoneyIsDueToRoll(t *testing.T) {
	trade := openSpread(t)
	trade.Plan = nil
	// The 30 put sold is in the money at 29, ten sessions before its expiry.
	day := calendar.Date(2026, 12, 30)
	session := journal.Session{Date: day, Bar: chart.Bar{Date: day, Close: 29}, Selic: 0.15}
	got := trade.Check(session, rules, never)
	if len(got) != 1 {
		t.Fatalf("roll: %+v", got)
	}
	n := got[0]
	// Bought back at the value in the money; the next series sold at least at
	// that, a month of the rate on the strike and 0.30; 10% fewer.
	if n.Kind != alerts.RollDue || n.Leg != "ABCDM300" || *n.Price != 1 || *n.Level < 1.64 || *n.Level > 1.67 || n.Quantity != 90 ||
		!n.Expiry.Equal(expiry) {
		t.Errorf("roll: %+v, sell at %v", n, *n.Level)
	}
	// Too early for a put, and out of the money.
	for _, s := range []journal.Session{
		{Date: calendar.Date(2026, 12, 15), Bar: chart.Bar{Close: 29}, Selic: 0.15},
		{Date: day, Bar: chart.Bar{Close: 31}, Selic: 0.15},
	} {
		if got := trade.Check(s, rules, never); len(got) != 0 {
			t.Errorf("%s at %v: %+v", s.Date, s.Bar.Close, got)
		}
	}
}

func TestACallSoldInTheMoneyRollsInTheWeekOfItsExpiry(t *testing.T) {
	s := spread()
	s.Key.Structure, s.Idea.Structure = strategy.BearCallSpread, strategy.BearCallSpread
	s.Legs = strategy.Position{{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDA300", Strike: 30, Price: 1, Quantity: 1},
		{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "ABCDA320", Strike: 32, Price: 0.3, Quantity: 1}}
	trade, err := journal.OpenTrade(s, journal.Entry{Quantity: 10, Day: monday, Legs: []journal.LegEntry{
		{Ticker: "ABCDA300", Side: strategy.Sell, Quantity: 10, Price: price(1)},
		{Ticker: "ABCDA320", Side: strategy.Buy, Quantity: 10, Price: price(0.3)}}}, monday, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for day, want := range map[time.Time]int{calendar.Date(2027, 1, 4): 0, calendar.Date(2027, 1, 11): 1} {
		got := trade.Check(journal.Session{Date: day, Bar: chart.Bar{Close: 31}, Selic: 0.15}, rules, never)
		if len(got) != want || want == 1 && got[0].Quantity != 9 {
			t.Errorf("%s: %+v", day, got)
		}
	}
}

func TestAMeshOfFencesAddsALotOnARise(t *testing.T) {
	first, last := openSpread(t), openSpread(t)
	for _, tr := range []*journal.Trade{&first, &last} {
		tr.Structure = strategy.LeveragedFence
	}
	lots := []journal.Lot{{Trade: first, Reference: 30}, {Trade: last, Reference: 31}}
	before := chart.Bar{Date: monday, Close: 31.5}
	got := journal.Mesh(lots, journal.Session{Date: tuesday, Bar: chart.Bar{Date: tuesday, Close: 32}, Before: &before}, rules)
	if len(got) != 1 || got[0].Kind != alerts.MeshStep || got[0].Direction != chart.Bullish || got[0].TradeID != last.ID ||
		math.Abs(*got[0].Level-31.93) > 1e-9 || *got[0].Price != 32 {
		t.Errorf("rise: %+v", got)
	}
	// Already past the step the session before: no news.
	before.Close = 32.1
	if got := journal.Mesh(lots, journal.Session{Date: tuesday, Bar: chart.Bar{Close: 32.5}, Before: &before}, rules); len(got) != 0 {
		t.Errorf("past already: %+v", got)
	}
	before.Close = 30.2
	got = journal.Mesh(lots, journal.Session{Date: tuesday, Bar: chart.Bar{Close: 29.8}, Before: &before}, rules)
	if len(got) != 1 || got[0].Direction != chart.Bearish || got[0].TradeID != first.ID || *got[0].Level != 30 {
		t.Errorf("fall: %+v", got)
	}
	if got := journal.Mesh(lots[:1], journal.Session{Date: tuesday, Bar: chart.Bar{Close: 32}}, rules); len(got) != 0 {
		t.Errorf("without the session before: %+v", got)
	}
}
