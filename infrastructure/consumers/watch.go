package consumers

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/internal/eventwire"
	"github.com/adirkuhn/b3core/internal/tenant"
)

// Checker checks the watchlists against a session.
type Checker interface {
	Execute(ctx context.Context, date time.Time, origin events.Origin) error
}

// WatchChecker checks the watchlists when a session is analysed. The
// watchlists belong to other tenants than the event, so the work leaves the
// transaction of the event and opens one per tenant; it adds nothing twice
// when it runs again.
type WatchChecker struct{ checker Checker }

var _ Handler = (*WatchChecker)(nil)

// NewWatchChecker returns the handler.
func NewWatchChecker(c Checker) *WatchChecker { return &WatchChecker{c} }

// Name implements Handler.
func (h *WatchChecker) Name() string { return "watch_checker" }

// EventType implements Handler.
func (h *WatchChecker) EventType() string { return events.TypeSessionAnalysed }

// Handle implements Handler.
func (h *WatchChecker) Handle(ctx context.Context, event eventwire.Envelope) error {
	return checkSession(ctx, h.checker, event)
}

// JournalChecker checks the open trades when a session is analysed, the
// same way as WatchChecker.
type JournalChecker struct{ checker Checker }

var _ Handler = (*JournalChecker)(nil)

// NewJournalChecker returns the handler.
func NewJournalChecker(c Checker) *JournalChecker { return &JournalChecker{c} }

// Name implements Handler.
func (h *JournalChecker) Name() string { return "journal_checker" }

// EventType implements Handler.
func (h *JournalChecker) EventType() string { return events.TypeSessionAnalysed }

// Handle implements Handler.
func (h *JournalChecker) Handle(ctx context.Context, event eventwire.Envelope) error {
	return checkSession(ctx, h.checker, event)
}

func checkSession(ctx context.Context, checker Checker, event eventwire.Envelope) error {
	var payload events.SessionPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	date, err := time.Parse(time.DateOnly, payload.Date)
	if err != nil {
		return fmt.Errorf("session date: %w", err)
	}
	return checker.Execute(tenant.Detached(ctx), date, originOf(event))
}

// QuotesChecker checks the entries of the watchlists against the delayed
// quotes of the session.
type QuotesChecker interface {
	Execute(ctx context.Context, origin events.Origin) error
}

// WatchQuotesChecker prices the followed entries when delayed quotes arrive.
// Like WatchChecker, it leaves the transaction of the event.
type WatchQuotesChecker struct{ checker QuotesChecker }

var _ Handler = (*WatchQuotesChecker)(nil)

// NewWatchQuotesChecker returns the handler.
func NewWatchQuotesChecker(c QuotesChecker) *WatchQuotesChecker { return &WatchQuotesChecker{c} }

// Name implements Handler.
func (h *WatchQuotesChecker) Name() string { return "watch_quotes_checker" }

// EventType implements Handler.
func (h *WatchQuotesChecker) EventType() string { return events.TypeQuotesUpdated }

// Handle implements Handler.
func (h *WatchQuotesChecker) Handle(ctx context.Context, event eventwire.Envelope) error {
	return h.checker.Execute(tenant.Detached(ctx), originOf(event))
}

// LiveChecker checks the watchlist of a user against the quotes of the
// user's Profit.
type LiveChecker interface {
	Execute(ctx context.Context, tenant, user uuid.UUID, origin events.Origin) error
}

// WatchLiveChecker prices the watchlist of a user when the user's Profit
// sends quotes. Like WatchChecker, it leaves the transaction of the event.
type WatchLiveChecker struct{ checker LiveChecker }

var _ Handler = (*WatchLiveChecker)(nil)

// NewWatchLiveChecker returns the handler.
func NewWatchLiveChecker(c LiveChecker) *WatchLiveChecker { return &WatchLiveChecker{c} }

// Name implements Handler.
func (h *WatchLiveChecker) Name() string { return "watch_live_checker" }

// EventType implements Handler.
func (h *WatchLiveChecker) EventType() string { return events.TypeRealtimeQuotesReceived }

// Handle implements Handler.
func (h *WatchLiveChecker) Handle(ctx context.Context, event eventwire.Envelope) error {
	var payload events.RealtimeQuotesPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	if payload.Quotes == 0 {
		return nil
	}
	return h.checker.Execute(tenant.Detached(ctx), event.TenantID, payload.UserID, originOf(event))
}
