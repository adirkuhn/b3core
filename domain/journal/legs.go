package journal

import (
	"errors"
	"math"
	"time"
	"unicode/utf8"

	"github.com/adirkuhn/b3core/domain/strategy"
)

var (
	// ErrInvalidLegs means that the legs do not match the position.
	ErrInvalidLegs = errors.New("journal: legs do not match the position")
	// ErrHasLegs means that the trade is closed leg by leg.
	ErrHasLegs = errors.New("journal: trade is closed leg by leg")
	// ErrLegNotFound means that the trade has no such leg.
	ErrLegNotFound = errors.New("journal: leg not found")
	// ErrLegClosed means that the leg was closed before.
	ErrLegClosed = errors.New("journal: leg is closed")
	// ErrLegOpen means that the leg has no exit to undo.
	ErrLegOpen = errors.New("journal: leg is open")
)

// scale is the number of units of Price in a real.
const scale = 10_000

// Price is the price of one share or option in ten-thousandths of a real,
// the precision of B3's files. It is never negative: the side of a leg
// tells whether it was paid or received.
type Price int64

// PriceOf rounds a price in reais, and returns false when it is not one.
func PriceOf(reais float64) (Price, bool) {
	if !(reais >= 0 && reais <= MaxPrice) { // false for NaN
		return 0, false
	}
	return Price(math.Round(reais * scale)), true
}

// Reais returns the price in reais.
func (p Price) Reais() float64 { return float64(p) / scale }

// Money is an amount in ten-thousandths of a real: positive when gained.
type Money int64

// Reais returns the amount in reais.
func (m Money) Reais() float64 { return float64(m) / scale }

// Contract names what a leg holds. Expiry is zero for a share, because
// B3 gives the ticker of an expired option to a new one.
type Contract struct {
	Ticker string
	Expiry time.Time
}

// Mark is the last known close of a contract.
type Mark struct {
	Price Price
	Day   time.Time
}

// LegExit is how a leg was closed.
type LegExit struct {
	Price Price
	Day   time.Time
	// Dust means that the option expired worthless ("virou pó").
	Dust bool
}

// Leg is a share or an option of a trade, in the units that were traded.
type Leg struct {
	// Position counts the legs from one, in the order of the suggestion.
	Position   int
	Side       strategy.Side
	Instrument strategy.Instrument
	Ticker     string
	// Strike is zero for a share.
	Strike float64
	// Expiry is the expiry of an option, and that of the trade for a share.
	Expiry   time.Time
	Quantity int64
	Entry    Price
	// Exit is nil while the leg is open.
	Exit *LegExit
}

// Contract returns what the leg holds.
func (l Leg) Contract() Contract {
	if l.Instrument == strategy.Stock {
		return Contract{Ticker: l.Ticker}
	}
	return Contract{Ticker: l.Ticker, Expiry: l.Expiry}
}

// held is the number of units held: negative when sold.
func (l Leg) held() int64 {
	if l.Side == strategy.Sell {
		return -l.Quantity
	}
	return l.Quantity
}

// profitAt is what the leg gains if it is worth the price.
func (l Leg) profitAt(p Price) Money { return Money(l.held() * int64(p-l.Entry)) }

// LegEntry is what a user enters for a leg of a new trade.
type LegEntry struct {
	Ticker   string
	Side     strategy.Side
	Quantity int64
	Price    Price
}

func legsOf(s strategy.Suggestion, entries []LegEntry) ([]Leg, error) {
	if len(entries) != len(s.Legs) {
		return nil, ErrInvalidLegs
	}
	legs := make([]Leg, len(entries))
	for i, e := range entries {
		l := s.Legs[i]
		if e.Ticker != l.Ticker || e.Side != l.Side {
			return nil, ErrInvalidLegs
		}
		if err := checkLeg(e.Quantity, e.Price); err != nil {
			return nil, err
		}
		expiry := s.Expiry
		if l.Later != nil {
			expiry = l.Later.Expiry
		}
		legs[i] = Leg{Position: i + 1, Side: l.Side, Instrument: l.Instrument, Ticker: l.Ticker, Strike: l.Strike,
			Expiry: expiry, Quantity: e.Quantity, Entry: e.Price}
	}
	return legs, nil
}

func checkLeg(quantity int64, p Price) error {
	switch {
	case quantity < 1 || quantity > MaxQuantity:
		return ErrInvalidQuantity
	case p < 0 || p > MaxPrice*scale:
		return ErrInvalidPrice
	}
	return nil
}

// perUnit returns the net price of the legs per unit of the trade:
// positive when paid and negative when received.
func perUnit(legs []Leg, price func(Leg) Price, units int64) float64 {
	var net int64
	for _, l := range legs {
		net += l.held() * int64(price(l))
	}
	return float64(net) / float64(scale*units)
}

// Adjustment corrects the entry of an open trade, with one change per leg
// of a trade with legs. Price is used only without legs.
type Adjustment struct {
	Quantity int64
	Price    float64
	Day      time.Time
	Notes    string
	Legs     []LegAdjustment
}

// LegAdjustment corrects the entry of a leg.
type LegAdjustment struct {
	Quantity int64
	Price    Price
}

// Adjust corrects what was entered when the trade was opened.
func (t *Trade) Adjust(a Adjustment, today time.Time) error {
	switch {
	case t.Exit != nil:
		return ErrClosed
	case a.Quantity < 1 || a.Quantity > MaxQuantity:
		return ErrInvalidQuantity
	case a.Day.After(today) || a.Day.After(t.ExpiresOn) || a.Day.After(t.firstExit()):
		return ErrInvalidDay
	case utf8.RuneCountInString(a.Notes) > MaxNotes:
		return ErrNotesTooLong
	}
	if len(t.Legs) == 0 {
		if len(a.Legs) > 0 {
			return ErrInvalidLegs
		}
		if !validPrice(a.Price) {
			return ErrInvalidPrice
		}
		t.EntryPrice = a.Price
	} else {
		if len(a.Legs) != len(t.Legs) {
			return ErrInvalidLegs
		}
		for _, l := range a.Legs {
			if err := checkLeg(l.Quantity, l.Price); err != nil {
				return err
			}
		}
		for i, l := range a.Legs {
			t.Legs[i].Quantity, t.Legs[i].Entry = l.Quantity, l.Price
		}
		t.EntryPrice = perUnit(t.Legs, func(l Leg) Price { return l.Entry }, a.Quantity)
	}
	t.Quantity, t.OpenedOn, t.Notes = a.Quantity, a.Day, a.Notes
	return nil
}

// firstExit returns the day the first leg was closed, or the far future.
func (t Trade) firstExit() time.Time {
	first := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	for _, l := range t.Legs {
		if l.Exit != nil && l.Exit.Day.Before(first) {
			first = l.Exit.Day
		}
	}
	return first
}

func (t *Trade) leg(position int) (*Leg, error) {
	if position < 1 || position > len(t.Legs) {
		return nil, ErrLegNotFound
	}
	return &t.Legs[position-1], nil
}

// CloseLeg records the exit of a leg, and closes the trade with the reason
// when it was the last open leg. A dust exit is worth nothing on the expiry
// of the option, and can be recorded only from that day on.
func (t *Trade) CloseLeg(position int, exit LegExit, reason Reason, today time.Time) (closed bool, err error) {
	l, err := t.leg(position)
	if err != nil {
		return false, err
	}
	if exit.Dust {
		exit.Price, exit.Day, reason = 0, l.Expiry, Expiry
	}
	switch {
	case l.Exit != nil:
		return false, ErrLegClosed
	case exit.Dust && (l.Instrument == strategy.Stock || today.Before(l.Expiry)):
		return false, ErrInvalidDay
	case exit.Price < 0 || exit.Price > MaxPrice*scale:
		return false, ErrInvalidPrice
	case exit.Day.Before(t.OpenedOn) || exit.Day.After(today):
		return false, ErrInvalidDay
	case reason != Target && reason != Stop && reason != Expiry && reason != Manual:
		return false, ErrInvalidReason
	}
	l.Exit = &exit
	last := exit.Day
	for _, other := range t.Legs {
		if other.Exit == nil {
			return false, nil
		}
		if other.Exit.Day.After(last) {
			last = other.Exit.Day
		}
	}
	t.Exit = &Exit{Price: perUnit(t.Legs, func(l Leg) Price { return l.Exit.Price }, t.Quantity), Day: last, Reason: reason}
	return true, nil
}

// ReopenLeg undoes the exit of a leg, and so reopens a closed trade.
func (t *Trade) ReopenLeg(position int) error {
	l, err := t.leg(position)
	if err != nil {
		return err
	}
	if l.Exit == nil {
		return ErrLegOpen
	}
	l.Exit, t.Exit = nil, nil
	return nil
}

// Contracts returns what the open legs hold, to be marked.
func (t Trade) Contracts() []Contract {
	var out []Contract
	for _, l := range t.Legs {
		if l.Exit == nil {
			out = append(out, l.Contract())
		}
	}
	return out
}

// Valuation is the result of a trade with legs.
type Valuation struct {
	// Realised sums up the closed legs.
	Realised Money
	// Open is what the open legs gain at their marks, and nil when one of
	// them has none.
	Open *Money
}

// Value sums up the legs, marking the open ones at the given closes.
func (t Trade) Value(marks map[Contract]Mark) Valuation {
	var v Valuation
	var open Money
	priced := true
	for _, l := range t.Legs {
		if l.Exit != nil {
			v.Realised += l.profitAt(l.Exit.Price)
			continue
		}
		m, ok := marks[l.Contract()]
		if !ok {
			priced = false
			continue
		}
		open += l.profitAt(m.Price)
	}
	if priced {
		v.Open = &open
	}
	return v
}
