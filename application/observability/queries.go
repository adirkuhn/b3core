package observability

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrInvalidCursor means that a cursor was not returned by a previous page.
	ErrInvalidCursor = errors.New("observability: invalid cursor")
	// ErrEventNotFound means that no such event exists.
	ErrEventNotFound = errors.New("observability: event not found")
)

// Event is an event of any tenant with its delivery state.
type Event struct {
	ID            uuid.UUID
	Type          string
	TenantID      uuid.UUID
	EntityURI     string
	ActorURI      string
	CorrelationID uuid.UUID
	OccurredAt    time.Time
	Delivery      string
}

// EventDetail adds what is too large for a list.
type EventDetail struct {
	Event
	Payload     json.RawMessage
	Attempts    int
	LastError   string
	ProcessedBy []string
}

// EventFilter selects a page. Empty fields match everything.
type EventFilter struct {
	Type     string
	TenantID uuid.NullUUID
	Cursor   string
	Limit    int
}

// DeadLetter is a failed delivery of any tenant.
type DeadLetter struct {
	ID         uuid.UUID
	EventID    uuid.UUID
	EventType  string
	TenantID   uuid.UUID
	EntityURI  string
	Source     string
	Consumer   string
	Reason     string
	Attempts   int
	Status     string
	CreatedAt  time.Time
	ResolvedAt *time.Time
}

// DeadLetterFilter selects a page. Empty fields match everything.
type DeadLetterFilter struct {
	Status string
	Cursor string
	Limit  int
}

// Page is a part of a list. NextCursor is empty on the last page.
type Page[T any] struct {
	Items      []T
	NextCursor string
}

// OutboxSummary counts events by delivery state.
type OutboxSummary struct {
	Pending         int
	Published       int
	Dead            int
	OldestPendingAt *time.Time
}

// Queries reads the operational data of all tenants. Only platform admins may
// see the results.
type Queries interface {
	Events(ctx context.Context, filter EventFilter) (Page[Event], error)
	Event(ctx context.Context, id uuid.UUID) (EventDetail, error)
	Outbox(ctx context.Context) (OutboxSummary, error)
	DeadLetters(ctx context.Context, filter DeadLetterFilter) (Page[DeadLetter], error)
	// DeadLetterTenant returns the owner of a dead letter, or
	// ErrDeadLetterNotFound of the domain.
	DeadLetterTenant(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
}
