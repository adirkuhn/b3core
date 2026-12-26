package strategy

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/urn"
)

var (
	// ErrNotFound means that the user has no such suggestion.
	ErrNotFound = errors.New("strategy: suggestion not found")
	// ErrNotOpen means that the suggestion was executed or ignored before.
	ErrNotOpen = errors.New("strategy: suggestion is not open")
)

// Key describes the situation in which a structure was chosen.
type Key struct {
	Underlying string
	Structure  Structure
	Regime     chart.Regime
	Bracket    Bracket
	Season     Season
}

// Scope tells which cases a win rate is based on.
type Scope string

// The scopes, from the narrowest.
const (
	SameSituation Scope = "same_situation"
	AnySeason     Scope = "any_season"
	AnyAsset      Scope = "any_asset"
)

// MinCases is the lowest number of cases that make a win rate.
const MinCases = 20

// History is a win rate with its basis.
type History struct {
	Wins  int
	Cases int
	Scope Scope
}

// Rate returns the share of winners.
func (h History) Rate() float64 { return float64(h.Wins) / float64(h.Cases) }

// ChooseHistory returns the first entry with enough cases, or nil. The entries
// go from the narrowest scope to the widest.
func ChooseHistory(entries []History) *History {
	for _, h := range entries {
		if h.Cases >= MinCases {
			return &h
		}
	}
	return nil
}

// Scenario is what the engine would have suggested after a past session.
type Scenario struct {
	Key
	Date   time.Time
	Expiry time.Time
	Legs   Position
	// Idea is the whole suggestion, nil for scenarios made before it was kept.
	Idea *Idea
}

// IdeaFilter chooses among the ideas of the latest session.
type IdeaFilter struct {
	// Structure and Underlying are empty for any.
	Structure  Structure
	Underlying string
	// Odds is ByTheoretical or ByChart; empty is ByTheoretical.
	Odds   Odds
	Offset int
	Limit  int
}

// Outcome is the result of a scenario. Profit is nil when it cannot be told.
type Outcome struct {
	Scenario
	Profit *float64
}

// Scenarios stores scenarios in the active transaction.
type Scenarios interface {
	// MissingSessions returns sessions without scenarios that have at least the
	// given number of earlier sessions: the newest session first, then the oldest.
	MissingSessions(ctx context.Context, earlier, limit int) ([]time.Time, error)
	// Optionable returns the assets with a known volatility on a day.
	Optionable(ctx context.Context, date time.Time) ([]string, error)
	Save(ctx context.Context, scenarios []Scenario) error
	// Expired returns unsettled scenarios whose expiry has been imported,
	// ordered by asset and expiry.
	Expired(ctx context.Context, limit int) ([]Scenario, error)
	Settle(ctx context.Context, outcomes []Outcome) error
	// Latest returns the scenarios of the newest session that keep their idea,
	// the most likely to profit in theory first but rate trades, which lend
	// money rather than take a view, last, and how many the filter
	// matches without its page.
	Latest(ctx context.Context, f IdeaFilter) ([]Scenario, int, error)
}

// Status tells what the user did with a suggestion.
type Status string

// The states.
const (
	Open     Status = "open"
	Executed Status = "executed"
	Ignored  Status = "ignored"
)

// Suggestion is an idea for one user.
type Suggestion struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Key
	// Date is the session whose prices were used.
	Date time.Time
	Idea
	// History is nil without enough cases.
	History *History
	// Outlook is nil for strategies built by hand and suggestions made before it.
	Outlook   *Outlook
	Status    Status
	CreatedAt time.Time
}

// URI returns the canonical URI.
func (s Suggestion) URI() string { return urn.New("suggestion", s.ID) }

// Filter selects a page of suggestions, newest first.
type Filter struct {
	Status Status
	// Odds lists by a chance, the highest first, paged by Offset; without
	// it the newest come first, paged by Before.
	Odds   Odds
	Before uuid.NullUUID
	Offset int
	Limit  int
}

// Suggestions stores suggestions in the active transaction of a tenant.
type Suggestions interface {
	// Add returns false when the user has the same suggestion already.
	Add(ctx context.Context, tenantID uuid.UUID, s Suggestion) (bool, error)
	// OfDay returns the suggestions of the engine to a user for an asset and
	// session, without the strategies built by hand.
	OfDay(ctx context.Context, userID uuid.UUID, underlying string, date time.Time) ([]Suggestion, error)
	// CountCustom counts the strategies a user built by hand on an asset for a session.
	CountCustom(ctx context.Context, userID uuid.UUID, underlying string, date time.Time) (int, error)
	List(ctx context.Context, userID uuid.UUID, filter Filter) ([]Suggestion, error)
	// Find returns ErrNotFound for suggestions of other users, too.
	Find(ctx context.Context, userID, id uuid.UUID) (Suggestion, error)
	// Decide changes an open suggestion, or returns ErrNotOpen.
	Decide(ctx context.Context, userID, id uuid.UUID, status Status) error
	// Histories counts settled scenarios and closed trades of the user, from
	// the narrowest scope to the widest.
	Histories(ctx context.Context, userID uuid.UUID, key Key) ([]History, error)
}
