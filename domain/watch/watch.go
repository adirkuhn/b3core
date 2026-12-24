// Package watch follows the shares a user chose after each session: the
// prices the user set, every setup of the chart and the ideas of options.
package watch

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
)

var (
	// ErrInvalid means that a ticker, a level or an entry cannot be.
	ErrInvalid = errors.New("watch: invalid")
	// ErrNotFound means that the user does not watch the share or the structure.
	ErrNotFound = errors.New("watch: not found")
	// ErrFull means that the list or the entries of a share are full.
	ErrFull = errors.New("watch: full")
	// ErrUnknownAsset means that no such share is traded.
	ErrUnknownAsset = errors.New("watch: unknown asset")
)

const (
	// MaxItems is how many shares a user watches.
	MaxItems = 50
	// MaxEntries is how many structures a user follows on a share.
	MaxEntries = 10
	// maxPrice bounds a level and an entry.
	maxPrice = 1e6
)

var (
	shareTicker = regexp.MustCompile(`^[A-Z][A-Z0-9]{3}[0-9]{1,2}$`)
	structure   = regexp.MustCompile(`^[a-z][a-z_]{2,39}$`)
)

// Entry is the net price at which a user would open a structure on the share:
// negative for a credit, as strategy.Position.Cost. An idea reaches it when
// it costs no more.
type Entry struct {
	Structure strategy.Structure
	Target    float64
	UpdatedAt time.Time
}

// Item is a share a user watches.
type Item struct {
	Ticker    string
	BuyBelow  *float64
	SellAbove *float64
	Entries   []Entry
	UpdatedAt time.Time
}

// NewItem checks a share and its levels.
func NewItem(ticker string, buyBelow, sellAbove *float64) (Item, error) {
	if !shareTicker.MatchString(ticker) {
		return Item{}, fmt.Errorf("%w: ticker %q", ErrInvalid, ticker)
	}
	for _, level := range []*float64{buyBelow, sellAbove} {
		if level != nil && (!(*level > 0) || *level > maxPrice) {
			return Item{}, fmt.Errorf("%w: a level must be a positive price", ErrInvalid)
		}
	}
	if buyBelow != nil && sellAbove != nil && *buyBelow >= *sellAbove {
		return Item{}, fmt.Errorf("%w: the price to buy must be below the price to sell", ErrInvalid)
	}
	return Item{Ticker: ticker, BuyBelow: buyBelow, SellAbove: sellAbove}, nil
}

// NewEntry checks an entry.
func NewEntry(s strategy.Structure, target float64) (Entry, error) {
	if s == strategy.Custom || !structure.MatchString(string(s)) {
		return Entry{}, fmt.Errorf("%w: structure %q", ErrInvalid, s)
	}
	if math.IsNaN(target) || math.Abs(target) > maxPrice {
		return Entry{}, fmt.Errorf("%w: entry %v", ErrInvalid, target)
	}
	return Entry{Structure: s, Target: target}, nil
}

// Idea is the best idea of a structure on the share after a session.
type Idea struct {
	Structure strategy.Structure
	Cost      float64
	Expiry    time.Time
}

// Session is what a session brought for a share. Before is the bar of the
// session before, and Earlier its ideas.
type Session struct {
	Date    time.Time
	Bar     *chart.Bar
	Before  *chart.Bar
	Signals []chart.Signal
	Ideas   []Idea
	Earlier []Idea
	// Previous is the session before; Before.Date when it is zero.
	Previous time.Time
}

func (s Session) previous() time.Time {
	if s.Previous.IsZero() && s.Before != nil {
		return s.Before.Date
	}
	return s.Previous
}

// setAfter tells whether a choice was made after the session before ended,
// so that what that session reached was not known then.
func (s Session) setAfter(at time.Time) bool {
	previous := s.previous()
	return !previous.IsZero() && at.After(previous.AddDate(0, 0, 1))
}

// Check returns the notifications that a session brings for an item. Their
// user, id and time are left to the caller.
func Check(item Item, rule alerts.Rule, s Session) []alerts.Notification {
	var out []alerts.Notification
	if rule.WatchLevels {
		out = append(out, levels(item, s)...)
	}
	if rule.WatchSetups {
		out = append(out, setups(item, s)...)
	}
	if rule.WatchIdeas {
		out = append(out, newIdeas(item, s)...)
	}
	return append(out, entries(item, s)...)
}

func levels(item Item, s Session) []alerts.Notification {
	if s.Bar == nil {
		return nil
	}
	var out []alerts.Notification
	reached := func(mark alerts.Mark, level *float64, price float64, beyond func(price, level float64) bool, before func(chart.Bar) float64) {
		if level == nil || !beyond(price, *level) {
			return
		}
		if s.Before != nil && beyond(before(*s.Before), *level) && !s.setAfter(item.UpdatedAt) {
			return
		}
		out = append(out, alerts.Notification{Kind: alerts.LevelReached, Ticker: item.Ticker, Date: s.Date, Mark: mark,
			Level: new(*level), Price: new(price)})
	}
	reached(alerts.BuyBelow, item.BuyBelow, s.Bar.Low, func(p, l float64) bool { return p <= l }, func(b chart.Bar) float64 { return b.Low })
	reached(alerts.SellAbove, item.SellAbove, s.Bar.High, func(p, l float64) bool { return p >= l }, func(b chart.Bar) float64 { return b.High })
	return out
}

func setups(item Item, s Session) []alerts.Notification {
	var out []alerts.Notification
	for _, signal := range s.Signals {
		kind, ok := chart.Saved{Signal: signal, New: true}.Tells(s.Date)
		if signal.Ticker != item.Ticker || !ok {
			continue
		}
		n := alerts.Notification{Kind: alerts.KindOf(kind), Ticker: item.Ticker, Date: signal.Setup.Date, Setup: signal.Setup.Name,
			Direction: signal.Setup.Direction, Level: signal.Setup.Level}
		if kind == chart.SignalConfirmed {
			n.ConfirmedOn = signal.Setup.ConfirmedOn
		}
		out = append(out, n)
	}
	return out
}

func find(ideas []Idea, s strategy.Structure) (Idea, bool) {
	for _, i := range ideas {
		if i.Structure == s {
			return i, true
		}
	}
	return Idea{}, false
}

func ideaNote(kind alerts.Kind, item Item, s Session, i Idea) alerts.Notification {
	return alerts.Notification{Kind: kind, Ticker: item.Ticker, Date: s.Date, Structure: string(i.Structure), Cost: new(i.Cost),
		Expiry: new(i.Expiry)}
}

// newIdeas are the structures that the session before did not have. A session
// before without any idea tells nothing: its ideas may not have been made.
func newIdeas(item Item, s Session) []alerts.Notification {
	if len(s.Earlier) == 0 {
		return nil
	}
	var out []alerts.Notification
	for _, i := range s.Ideas {
		if _, known := find(s.Earlier, i.Structure); !known {
			out = append(out, ideaNote(alerts.IdeaNew, item, s, i))
		}
	}
	return out
}

func entries(item Item, s Session) []alerts.Notification {
	var out []alerts.Notification
	for _, e := range item.Entries {
		i, ok := find(s.Ideas, e.Structure)
		if !ok || i.Cost > e.Target {
			continue
		}
		if before, ok := find(s.Earlier, e.Structure); ok && before.Cost <= e.Target && !s.setAfter(e.UpdatedAt) {
			continue
		}
		n := ideaNote(alerts.EntryReached, item, s, i)
		n.Level = new(e.Target)
		out = append(out, n)
	}
	return out
}

// Owner is a user of a tenant.
type Owner struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
}

// Repository keeps the watchlists. Every method but Tenants runs in the
// transaction of a tenant.
type Repository interface {
	List(ctx context.Context, user uuid.UUID) ([]Item, error)
	// All returns the items of every user of the tenant, by user.
	All(ctx context.Context) (map[uuid.UUID][]Item, error)
	// Save adds or changes an item, keeping its entries. It returns ErrFull
	// past MaxItems.
	Save(ctx context.Context, owner Owner, item Item) (Item, error)
	Remove(ctx context.Context, user uuid.UUID, ticker string) (bool, error)
	// SaveEntry returns ErrNotFound when the share is not watched, and ErrFull
	// past MaxEntries.
	SaveEntry(ctx context.Context, owner Owner, ticker string, entry Entry) (Entry, error)
	RemoveEntry(ctx context.Context, user uuid.UUID, ticker string, s strategy.Structure) (bool, error)
	// Tenants returns the tenants with a watchlist, in the system tenant.
	Tenants(ctx context.Context) ([]uuid.UUID, error)
}
