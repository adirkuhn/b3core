package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	app "github.com/adirkuhn/b3core/application/observability"
	"github.com/adirkuhn/b3core/domain/observability"
)

// ObservabilityQueries implements the admin queries. Its connection must use
// the admin role, whose policies show the rows of all tenants.
type ObservabilityQueries struct {
	db *gorm.DB
}

var _ app.Queries = ObservabilityQueries{}

// NewObservabilityQueries returns the queries for the given pool.
func NewObservabilityQueries(db *gorm.DB) ObservabilityQueries {
	return ObservabilityQueries{db: db}
}

type eventRow struct {
	app.Event
	Attempts  int
	LastError string
	Payload   []byte
}

// Events implements app.Queries. Event IDs increase with time, so they serve as
// the cursor.
func (q ObservabilityQueries) Events(ctx context.Context, f app.EventFilter) (app.Page[app.Event], error) {
	var before uuid.NullUUID
	if f.Cursor != "" {
		id, err := uuid.Parse(f.Cursor)
		if err != nil {
			return app.Page[app.Event]{}, app.ErrInvalidCursor
		}
		before = uuid.NullUUID{UUID: id, Valid: true}
	}
	query := q.db.WithContext(ctx).Table("domain_events e").
		Select("e.event_id AS id, e.type, e.tenant_id, e.entity_uri, e.actor_uri, e.correlation_id, e.occurred_at, o.status AS delivery").
		Joins("JOIN outbox o USING (event_id)").
		Order("e.event_id DESC").Limit(f.Limit + 1)
	if before.Valid {
		query = query.Where("e.event_id < ?", before.UUID)
	}
	if f.Type != "" {
		query = query.Where("e.type = ?", f.Type)
	}
	if f.TenantID.Valid {
		query = query.Where("e.tenant_id = ?", f.TenantID.UUID)
	}
	var items []app.Event
	if err := query.Scan(&items).Error; err != nil {
		return app.Page[app.Event]{}, fmt.Errorf("list events: %w", err)
	}
	return page(items, f.Limit, func(e app.Event) string { return e.ID.String() }), nil
}

// Event implements app.Queries.
func (q ObservabilityQueries) Event(ctx context.Context, id uuid.UUID) (app.EventDetail, error) {
	db := q.db.WithContext(ctx)
	var row eventRow
	found := db.Raw(`
		SELECT e.event_id AS id, e.type, e.tenant_id, e.entity_uri, e.actor_uri, e.correlation_id, e.occurred_at,
		       o.status AS delivery, o.attempts, coalesce(o.last_error, '') AS last_error, e.payload
		FROM domain_events e
		JOIN outbox o USING (event_id)
		WHERE e.event_id = ?`, id).Scan(&row)
	if found.Error != nil {
		return app.EventDetail{}, fmt.Errorf("find event: %w", found.Error)
	}
	if found.RowsAffected == 0 {
		return app.EventDetail{}, app.ErrEventNotFound
	}
	detail := app.EventDetail{Event: row.Event, Payload: row.Payload, Attempts: row.Attempts, LastError: row.LastError}
	err := db.Raw("SELECT consumer FROM processed_events WHERE event_id = ? ORDER BY consumer", id).Scan(&detail.ProcessedBy).Error
	if err != nil {
		return app.EventDetail{}, fmt.Errorf("find consumers: %w", err)
	}
	return detail, nil
}

// Outbox implements app.Queries.
func (q ObservabilityQueries) Outbox(ctx context.Context) (app.OutboxSummary, error) {
	var summary app.OutboxSummary
	err := q.db.WithContext(ctx).Raw(`
		SELECT count(*) FILTER (WHERE o.status = 'pending') AS pending,
		       count(*) FILTER (WHERE o.status = 'published') AS published,
		       count(*) FILTER (WHERE o.status = 'dead') AS dead,
		       min(e.occurred_at) FILTER (WHERE o.status = 'pending') AS oldest_pending_at
		FROM outbox o
		JOIN domain_events e USING (event_id)`).Scan(&summary).Error
	if err != nil {
		return app.OutboxSummary{}, fmt.Errorf("summarise outbox: %w", err)
	}
	return summary, nil
}

// DeadLetters implements app.Queries.
func (q ObservabilityQueries) DeadLetters(ctx context.Context, f app.DeadLetterFilter) (app.Page[app.DeadLetter], error) {
	query := q.db.WithContext(ctx).Table("dead_letters d").
		Select(`d.id, d.event_id, e.type AS event_type, d.tenant_id, e.entity_uri, d.source, coalesce(d.consumer, '') AS consumer,
			d.reason, d.attempts, d.status, d.created_at, d.resolved_at`).
		Joins("JOIN domain_events e USING (event_id)").
		Order("d.created_at DESC, d.id DESC").Limit(f.Limit + 1)
	if f.Cursor != "" {
		at, id, err := parseTimeCursor(f.Cursor)
		if err != nil {
			return app.Page[app.DeadLetter]{}, err
		}
		query = query.Where("(d.created_at, d.id) < (?, ?)", at, id)
	}
	if f.Status != "" {
		query = query.Where("d.status = ?", f.Status)
	}
	var items []app.DeadLetter
	if err := query.Scan(&items).Error; err != nil {
		return app.Page[app.DeadLetter]{}, fmt.Errorf("list dead letters: %w", err)
	}
	return page(items, f.Limit, func(d app.DeadLetter) string {
		return strconv.FormatInt(d.CreatedAt.UnixMicro(), 10) + "_" + d.ID.String()
	}), nil
}

// DeadLetterTenant implements app.Queries.
func (q ObservabilityQueries) DeadLetterTenant(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	var row struct{ TenantID uuid.UUID }
	err := q.db.WithContext(ctx).Table("dead_letters").Select("tenant_id").Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return uuid.Nil, observability.ErrDeadLetterNotFound
	}
	return row.TenantID, err
}

func parseTimeCursor(cursor string) (time.Time, uuid.UUID, error) {
	micros, rest, _ := strings.Cut(cursor, "_")
	at, timeErr := strconv.ParseInt(micros, 10, 64)
	id, idErr := uuid.Parse(rest)
	if timeErr != nil || idErr != nil {
		return time.Time{}, uuid.Nil, app.ErrInvalidCursor
	}
	return time.UnixMicro(at), id, nil
}

// page cuts the extra row that shows whether another page follows.
func page[T any](items []T, limit int, cursor func(T) string) app.Page[T] {
	if len(items) <= limit {
		return app.Page[T]{Items: items}
	}
	items = items[:limit]
	return app.Page[T]{Items: items, NextCursor: cursor(items[limit-1])}
}
