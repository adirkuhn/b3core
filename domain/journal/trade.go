// Package journal records the trades that users made from suggestions.
package journal

import (
	"context"
	"errors"
	"math"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/urn"
)

var (
	// ErrNotFound means that the user has no such trade.
	ErrNotFound = errors.New("journal: trade not found")
	// ErrClosed means that the trade was closed before.
	ErrClosed = errors.New("journal: trade is closed")
	// ErrInvalidQuantity means zero, negative or absurdly many units.
	ErrInvalidQuantity = errors.New("journal: invalid quantity")
	// ErrInvalidPrice means that the price is not a usable number.
	ErrInvalidPrice = errors.New("journal: invalid price")
	// ErrInvalidDay means that the day does not fit the trade.
	ErrInvalidDay = errors.New("journal: invalid day")
	// ErrInvalidReason means that the reason is unknown.
	ErrInvalidReason = errors.New("journal: invalid reason")
	// ErrNotesTooLong means that the notes exceed MaxNotes.
	ErrNotesTooLong = errors.New("journal: notes are too long")
)

// Limits of a trade.
const (
	MaxQuantity = 100_000_000
	MaxPrice    = 1_000_000
	MaxNotes    = 1000
)

// Reason tells why a trade was closed.
type Reason string

// The reasons.
const (
	Target Reason = "target"
	Stop   Reason = "stop"
	Expiry Reason = "expiry"
	Manual Reason = "manual"
)

// Exit is the end of a trade.
type Exit struct {
	Price  float64
	Day    time.Time
	Reason Reason
}

// Trade is an executed suggestion. Prices are net per unit of the position:
// positive when paid and negative when received.
type Trade struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	SuggestionID uuid.UUID
	Underlying   string
	Structure    strategy.Structure
	ExpiresOn    time.Time
	Quantity     int64
	EntryPrice   float64
	OpenedOn     time.Time
	// Exit is nil while the trade is open.
	Exit *Exit
	// Legs are empty in trades entered by their net price only.
	Legs []Leg
	// Plan is nil until the user sets one.
	Plan      *Plan
	Notes     string
	CreatedAt time.Time
}

// URI returns the canonical URI.
func (t Trade) URI() string { return urn.New("trade", t.ID) }

// Profit returns false while the trade is open.
func (t Trade) Profit() (float64, bool) {
	if t.Exit == nil {
		return 0, false
	}
	return (t.Exit.Price - t.EntryPrice) * float64(t.Quantity), true
}

// Entry is what a user enters for a new trade: either the net price per
// unit or one entry per leg of the suggestion, in its order.
type Entry struct {
	Quantity int64
	Price    float64
	Day      time.Time
	Notes    string
	Legs     []LegEntry
}

// OpenTrade creates a trade from a suggestion.
func OpenTrade(s strategy.Suggestion, entry Entry, today, now time.Time) (Trade, error) {
	switch {
	case entry.Quantity < 1 || entry.Quantity > MaxQuantity:
		return Trade{}, ErrInvalidQuantity
	case len(entry.Legs) == 0 && !validPrice(entry.Price):
		return Trade{}, ErrInvalidPrice
	case entry.Day.Before(s.Date) || entry.Day.After(today) || entry.Day.After(s.Expiry):
		return Trade{}, ErrInvalidDay
	case utf8.RuneCountInString(entry.Notes) > MaxNotes:
		return Trade{}, ErrNotesTooLong
	}
	t := Trade{
		ID: uuid.Must(uuid.NewV7()), UserID: s.UserID, SuggestionID: s.ID, Underlying: s.Underlying, Structure: s.Key.Structure,
		ExpiresOn: s.Expiry, Quantity: entry.Quantity, EntryPrice: entry.Price, OpenedOn: entry.Day, Notes: entry.Notes, CreatedAt: now,
	}
	if len(entry.Legs) > 0 {
		legs, err := legsOf(s, entry.Legs)
		if err != nil {
			return Trade{}, err
		}
		t.Legs, t.EntryPrice = legs, perUnit(legs, func(l Leg) Price { return l.Entry }, entry.Quantity)
	}
	return t, nil
}

// Close ends the trade.
func (t *Trade) Close(exit Exit, today time.Time) error {
	switch {
	case t.Exit != nil:
		return ErrClosed
	case len(t.Legs) > 0:
		return ErrHasLegs
	case !validPrice(exit.Price):
		return ErrInvalidPrice
	case exit.Day.Before(t.OpenedOn) || exit.Day.After(today):
		return ErrInvalidDay
	case exit.Reason != Target && exit.Reason != Stop && exit.Reason != Expiry && exit.Reason != Manual:
		return ErrInvalidReason
	}
	t.Exit = &exit
	return nil
}

func validPrice(price float64) bool { return math.Abs(price) <= MaxPrice } // false for NaN

// Result sums up the closed trades of one structure.
type Result struct {
	Structure strategy.Structure
	Trades    int
	Wins      int
	Profit    float64
}

// Summary sums up what a user did.
type Summary struct {
	Executed int
	Ignored  int
	Results  []Result
}

// Filter selects a page of trades, newest first.
type Filter struct {
	// Closed selects open or closed trades, and nil both.
	Closed *bool
	Before uuid.NullUUID
	Limit  int
}

// Trades stores trades in the active transaction of a tenant.
type Trades interface {
	Add(ctx context.Context, tenantID uuid.UUID, trade Trade) error
	List(ctx context.Context, userID uuid.UUID, filter Filter) ([]Trade, error)
	// Find returns ErrNotFound for trades of other users, too.
	Find(ctx context.Context, userID, id uuid.UUID) (Trade, error)
	// FindForUpdate is Find that locks the trade until the transaction ends.
	FindForUpdate(ctx context.Context, userID, id uuid.UUID) (Trade, error)
	// SaveExit returns ErrClosed when another request closed the trade first.
	SaveExit(ctx context.Context, trade Trade) error
	// Save stores the entry, the legs and the exit of a trade found for update.
	Save(ctx context.Context, trade Trade) error
	Summary(ctx context.Context, userID uuid.UUID) (Summary, error)
	// SavePlan stores the plan of an open trade, or returns ErrClosed.
	SavePlan(ctx context.Context, trade Trade) error
}

// OpenTrades reads the open trades of a tenant across its users, for the
// checks after each session.
type OpenTrades interface {
	Open(ctx context.Context) ([]Trade, error)
	// Tenants returns the tenants with an open trade.
	Tenants(ctx context.Context) ([]uuid.UUID, error)
}
