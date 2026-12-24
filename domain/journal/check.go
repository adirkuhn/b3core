package journal

import (
	"math"
	"slices"
	"time"

	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// CheckRules are the numbers an admin sets for the checks of the journal.
type CheckRules struct {
	// RollExtrinsic is the least time value, in reais, of the series an
	// option rolls to.
	RollExtrinsic float64
	// RollReduction is the share of the options left behind at a roll.
	RollReduction float64
	// MeshStep is the rise, as a share of the price, past the last lot of a
	// mesh of fences that calls for the next one.
	MeshStep float64
}

// Session is what a session tells about the share of a trade.
type Session struct {
	Date time.Time
	// Bar is the session of the share, and Before the one before it.
	Bar    chart.Bar
	Before *chart.Bar
	// Marks are the last closes of the open legs.
	Marks map[Contract]Mark
	Selic float64
}

// Told tells whether a kind was told for the trade since its plan, for a leg
// when it is not empty.
type Told func(kind alerts.Kind, leg string) bool

const (
	// A call sold in the money rolls in the week of its expiry, a put from
	// twelve sessions before it.
	callRollSessions, putRollSessions = 5, 12
	// rollSessions is the month the next series adds.
	rollSessions = 21
)

func (t Trade) notification(kind alerts.Kind, day time.Time) alerts.Notification {
	return alerts.Notification{UserID: t.UserID, Kind: kind, Ticker: t.Underlying, Date: day, Structure: string(t.Structure),
		TradeID: t.ID}
}

// Check returns what the session tells about an open trade: its stop, its
// target, its point to manage and the options sold in the money due to roll.
func (t Trade) Check(s Session, r CheckRules, told Told) []alerts.Notification {
	if t.Exit != nil {
		return nil
	}
	var out []alerts.Notification
	if p := t.Plan; p != nil {
		if total, ok := t.result(s); ok {
			if p.StopLoss != nil && -total >= *p.StopLoss-1e-9 && !told(alerts.StopReached, "") {
				n := t.notification(alerts.StopReached, s.Date)
				n.Level, n.Price = new(*p.StopLoss), new(total)
				out = append(out, n)
			}
			if p.TakeProfit != nil && total >= *p.TakeProfit-1e-9 && !told(alerts.TargetReached, "") {
				n := t.notification(alerts.TargetReached, s.Date)
				n.Level, n.Price = new(*p.TakeProfit), new(total)
				out = append(out, n)
			}
		}
		if p.ManageAt != nil && p.ManageFrom != nil && !told(alerts.ManagePoint, "") {
			below := *p.ManageAt < *p.ManageFrom
			if below && s.Bar.Low <= *p.ManageAt || !below && s.Bar.High >= *p.ManageAt {
				n := t.notification(alerts.ManagePoint, s.Date)
				n.Level, n.Price = new(*p.ManageAt), new(s.Bar.Close)
				out = append(out, n)
			}
		}
	}
	for _, l := range t.Legs {
		if n, ok := t.roll(l, s, r); ok && !told(alerts.RollDue, l.Ticker) {
			out = append(out, n)
		}
	}
	return out
}

// result is the gain of the trade in reais at the marks of the session.
func (t Trade) result(s Session) (float64, bool) {
	if len(t.Legs) == 0 {
		return 0, false
	}
	for _, c := range t.Contracts() {
		if m, ok := s.Marks[c]; !ok || !m.Day.Equal(s.Date) {
			return 0, false
		}
	}
	v := t.Value(s.Marks)
	if v.Open == nil {
		return 0, false
	}
	return math.Round((v.Realised+*v.Open).Reais()*100) / 100, true
}

// roll tells an option sold in the money in the sessions before its expiry:
// buy it back at its value in the money and sell the next series for at least
// that, a month of the Selic on the strike and the least time value.
func (t Trade) roll(l Leg, s Session, r CheckRules) (alerts.Notification, bool) {
	if l.Exit != nil || l.Side != strategy.Sell || l.Instrument == strategy.Stock {
		return alerts.Notification{}, false
	}
	intrinsic, window := s.Bar.Close-l.Strike, callRollSessions
	if l.Instrument == strategy.Put {
		intrinsic, window = l.Strike-s.Bar.Close, putRollSessions
	}
	left := calendar.SessionsBetween(s.Date, l.Expiry)
	if intrinsic <= 0 || left < 1 || left > window {
		return alerts.Notification{}, false
	}
	carry := l.Strike * (math.Pow(1+s.Selic, float64(rollSessions)/pricing.SessionsPerYear) - 1)
	n := t.notification(alerts.RollDue, s.Date)
	n.Leg, n.Expiry = l.Ticker, new(l.Expiry)
	n.Price = new(math.Round(intrinsic*100) / 100)
	n.Level = new(math.Ceil((intrinsic+carry+r.RollExtrinsic)*100-1e-6) / 100)
	n.Quantity = max(1, int64(math.Floor(float64(l.Quantity)*(1-r.RollReduction))))
	return n, true
}

// Lot is a trade of a mesh of fences and the close of the share on the day
// it opened.
type Lot struct {
	Trade
	Reference float64
}

// Mesh tells, for the open fences of a user on one share, a close that
// crossed a step above the last lot, for the next one, or below the first,
// to close them and turn to a rise.
func Mesh(lots []Lot, s Session, r CheckRules) []alerts.Notification {
	if len(lots) == 0 || s.Before == nil {
		return nil
	}
	sorted := slices.Clone(lots)
	slices.SortStableFunc(sorted, func(a, b Lot) int { return a.OpenedOn.Compare(b.OpenedOn) })
	first, last := sorted[0], sorted[len(sorted)-1]
	step := last.Reference * (1 + r.MeshStep)
	switch {
	case s.Before.Close < step && s.Bar.Close >= step:
		n := last.notification(alerts.MeshStep, s.Date)
		n.Direction, n.Level, n.Price = chart.Bullish, new(step), new(s.Bar.Close)
		return []alerts.Notification{n}
	case s.Before.Close >= first.Reference && s.Bar.Close < first.Reference:
		n := first.notification(alerts.MeshStep, s.Date)
		n.Direction, n.Level, n.Price = chart.Bearish, new(first.Reference), new(s.Bar.Close)
		return []alerts.Notification{n}
	}
	return nil
}

// Fences tells the structures that a mesh is made of.
func Fences(s strategy.Structure) bool { return s == strategy.Fence || s == strategy.LeveragedFence }
