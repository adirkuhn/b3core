package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application/observability"
	"github.com/adirkuhn/b3core/application/settings"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/urn"
	"github.com/adirkuhn/b3core/internal/eventwire"
)

const (
	defaultPageSize = 50
	maxPageSize     = 100
)

type list[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

type settingValue struct {
	Value string `json:"value" validate:"required,max=2000"`
}

type settingView struct {
	Key         string `json:"key"`
	Description string `json:"description"`
	Secret      bool   `json:"secret"`
	IsSet       bool   `json:"is_set"`
	Default     string `json:"default,omitempty"`
	Value       string `json:"value,omitempty"`
}

type eventTypeView struct {
	Type          string   `json:"type"`
	Subject       string   `json:"subject"`
	SchemaVersion int      `json:"schema_version"`
	Description   string   `json:"description"`
	Consumers     []string `json:"consumers"`
}

type eventView struct {
	ID            uuid.UUID `json:"id"`
	URI           string    `json:"uri"`
	Type          string    `json:"type"`
	TenantID      uuid.UUID `json:"tenant_id"`
	EntityURI     string    `json:"entity_uri"`
	ActorURI      string    `json:"actor_uri"`
	CorrelationID uuid.UUID `json:"correlation_id"`
	OccurredAt    time.Time `json:"occurred_at"`
	Delivery      string    `json:"delivery"`
}

type eventDetailView struct {
	Event       eventView       `json:"event"`
	Payload     json.RawMessage `json:"payload"`
	Attempts    int             `json:"attempts"`
	LastError   string          `json:"last_error,omitempty"`
	ProcessedBy []string        `json:"processed_by"`
}

type outboxView struct {
	Pending         int        `json:"pending"`
	Published       int        `json:"published"`
	Dead            int        `json:"dead"`
	OldestPendingAt *time.Time `json:"oldest_pending_at,omitempty"`
}

type deadLetterView struct {
	ID         uuid.UUID  `json:"id"`
	EventID    uuid.UUID  `json:"event_id"`
	EventType  string     `json:"event_type"`
	TenantID   uuid.UUID  `json:"tenant_id"`
	EntityURI  string     `json:"entity_uri"`
	Source     string     `json:"source"`
	Consumer   string     `json:"consumer,omitempty"`
	Reason     string     `json:"reason"`
	Attempts   int        `json:"attempts"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
}

// requirePlatformAdmin must run after requireSession.
func requirePlatformAdmin(c *gin.Context) {
	if !userOf(c).PlatformAdmin {
		abort(c, http.StatusForbidden, "FORBIDDEN")
	}
}

// originOf names the user of the request as the cause of an event.
func originOf(c *gin.Context) events.Origin {
	return events.Origin{ActorURI: identity.URI(userOf(c).UserID), CorrelationID: correlationID(c)}
}

func (d Admin) listSettings(c *gin.Context) {
	found, err := d.ListSettings.Execute(c.Request.Context())
	if err != nil {
		d.fail(c, err)
		return
	}
	items := make([]settingView, len(found))
	for i, s := range found {
		items[i] = settingView{Key: s.Key, Description: s.Description, Secret: s.Secret, IsSet: s.IsSet, Default: s.Default, Value: s.Value}
	}
	c.JSON(http.StatusOK, list[settingView]{Items: items})
}

func (d Admin) changeSetting(c *gin.Context) {
	var body settingValue
	if !decode(c, &body) {
		return
	}
	d.finish(c, d.ChangeSetting.Execute(c.Request.Context(), settings.ChangeSettingInput{
		Key: c.Param("key"), Value: body.Value, Origin: originOf(c),
	}))
}

func (d Admin) resetSetting(c *gin.Context) {
	d.finish(c, d.ResetSetting.Execute(c.Request.Context(), settings.ResetSettingInput{Key: c.Param("key"), Origin: originOf(c)}))
}

func (d Admin) listEventTypes(c *gin.Context) {
	catalog := events.Catalog()
	items := make([]eventTypeView, len(catalog))
	for i, def := range catalog {
		items[i] = eventTypeView{
			Type: def.Type, Subject: eventwire.SubjectPrefix + def.Type, SchemaVersion: def.SchemaVersion,
			Description: def.Description, Consumers: append([]string{}, d.Consumers[def.Type]...),
		}
	}
	c.JSON(http.StatusOK, list[eventTypeView]{Items: items})
}

func (d Admin) listEvents(c *gin.Context) {
	limit, ok := pageSize(c)
	if !ok {
		return
	}
	filter := observability.EventFilter{Type: c.Query("type"), Cursor: c.Query("cursor"), Limit: limit}
	if text := c.Query("tenant_id"); text != "" {
		id, err := uuid.Parse(text)
		if err != nil {
			invalidParameter(c, "tenant_id")
			return
		}
		filter.TenantID = uuid.NullUUID{UUID: id, Valid: true}
	}
	found, err := d.Queries.Events(c.Request.Context(), filter)
	if err != nil {
		d.fail(c, err)
		return
	}
	items := make([]eventView, len(found.Items))
	for i, e := range found.Items {
		items[i] = viewEvent(e)
	}
	c.JSON(http.StatusOK, list[eventView]{Items: items, NextCursor: found.NextCursor})
}

func (d Admin) getEvent(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	found, err := d.Queries.Event(c.Request.Context(), id)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, eventDetailView{
		Event: viewEvent(found.Event), Payload: found.Payload, Attempts: found.Attempts, LastError: found.LastError,
		ProcessedBy: append([]string{}, found.ProcessedBy...),
	})
}

func viewEvent(e observability.Event) eventView {
	return eventView{
		ID: e.ID, URI: urn.New("event", e.ID), Type: e.Type, TenantID: e.TenantID, EntityURI: e.EntityURI,
		ActorURI: e.ActorURI, CorrelationID: e.CorrelationID, OccurredAt: e.OccurredAt, Delivery: e.Delivery,
	}
}

func (d Admin) getOutbox(c *gin.Context) {
	found, err := d.Queries.Outbox(c.Request.Context())
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, outboxView(found))
}

func (d Admin) listDeadLetters(c *gin.Context) {
	limit, ok := pageSize(c)
	if !ok {
		return
	}
	status := c.Query("status")
	if !slices.Contains([]string{"", "open", "retried", "archived"}, status) {
		invalidParameter(c, "status")
		return
	}
	found, err := d.Queries.DeadLetters(c.Request.Context(),
		observability.DeadLetterFilter{Status: status, Cursor: c.Query("cursor"), Limit: limit})
	if err != nil {
		d.fail(c, err)
		return
	}
	items := make([]deadLetterView, len(found.Items))
	for i, item := range found.Items {
		items[i] = deadLetterView(item)
	}
	c.JSON(http.StatusOK, list[deadLetterView]{Items: items, NextCursor: found.NextCursor})
}

// resolveDeadLetter runs the use case for the tenant that owns the dead letter.
func (d Admin) resolveDeadLetter(resolve ResolveDeadLetter) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		tenant, err := d.Queries.DeadLetterTenant(c.Request.Context(), id)
		if err != nil {
			d.fail(c, err)
			return
		}
		d.finish(c, resolve.Execute(c.Request.Context(), observability.DeadLetterInput{
			TenantID: tenant, DeadLetterID: id, Origin: originOf(c),
		}))
	}
}

// finish answers a change that returns no content.
func (d Base) finish(c *gin.Context, err error) {
	if err != nil {
		d.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func pathID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		invalidParameter(c, "id")
	}
	return id, err == nil
}

func pageSize(c *gin.Context) (int, bool) { return queryInt(c, "limit", defaultPageSize, maxPageSize) }

func queryInt(c *gin.Context, name string, missing, highest int) (int, bool) {
	text := c.Query(name)
	if text == "" {
		return missing, true
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > highest {
		invalidParameter(c, name)
		return 0, false
	}
	return n, true
}

func invalidParameter(c *gin.Context, name string) {
	abort(c, http.StatusBadRequest, "INVALID_PARAMETER", fieldError{Field: name, Code: "INVALID"})
}
