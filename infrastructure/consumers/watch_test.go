package consumers_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/infrastructure/consumers"
	"github.com/adirkuhn/b3core/internal/txctx"
)

type checkCalls struct {
	date     time.Time
	origin   events.Origin
	detached bool
}

func (c *checkCalls) Execute(ctx context.Context, date time.Time, origin events.Origin) error {
	_, err := txctx.FromContext(ctx)
	c.date, c.origin, c.detached = date, origin, err != nil
	return nil
}

func TestTheWatchlistsAreCheckedOutsideTheTransactionOfTheEvent(t *testing.T) {
	for _, name := range []string{"watch_checker", "journal_checker"} {
		t.Run(name, func(t *testing.T) { checkedOutside(t, name) })
	}
}

func checkedOutside(t *testing.T, name string) {
	calls := &checkCalls{}
	var handler consumers.Handler
	for _, h := range consumers.Handlers(consumers.Deps{Checker: calls, Journal: calls}) {
		if h.EventType() == events.TypeSessionAnalysed && h.Name() == name {
			handler = h
		}
	}
	if handler == nil {
		t.Fatalf("no handler %s", name)
	}
	event := envelope(t, events.TypeSessionAnalysed, events.SessionPayload{Date: "2026-12-22"})
	if err := handler.Handle(txctx.With(t.Context(), &gorm.DB{}), event); err != nil {
		t.Fatal(err)
	}
	if !calls.date.Equal(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)) || !calls.detached || calls.origin.CausationID.UUID != event.EventID {
		t.Errorf("calls = %+v", calls)
	}
	if err := handler.Handle(t.Context(), envelope(t, events.TypeSessionAnalysed, events.SessionPayload{Date: "x"})); err == nil {
		t.Error("a bad date passes")
	}
}

type quotesCalls struct {
	origin   events.Origin
	detached bool
}

func (c *quotesCalls) Execute(ctx context.Context, origin events.Origin) error {
	_, err := txctx.FromContext(ctx)
	c.origin, c.detached = origin, err != nil
	return nil
}

func TestTheEntriesArePricedWhenQuotesArrive(t *testing.T) {
	calls := &quotesCalls{}
	var handler consumers.Handler
	for _, h := range consumers.Handlers(consumers.Deps{Quotes: calls}) {
		if h.EventType() == events.TypeQuotesUpdated {
			handler = h
		}
	}
	if handler == nil || handler.Name() != "watch_quotes_checker" {
		t.Fatalf("handler = %v", handler)
	}
	event := envelope(t, events.TypeQuotesUpdated, events.QuotesPayload{})
	if err := handler.Handle(txctx.With(t.Context(), &gorm.DB{}), event); err != nil || !calls.detached || calls.origin.CausationID.UUID != event.EventID {
		t.Errorf("calls = %+v, %v", calls, err)
	}
}

type liveCalls struct {
	tenant, user uuid.UUID
	origin       events.Origin
	detached     bool
	calls        int
}

func (c *liveCalls) Execute(ctx context.Context, tenant, user uuid.UUID, origin events.Origin) error {
	_, err := txctx.FromContext(ctx)
	c.tenant, c.user, c.origin, c.detached = tenant, user, origin, err != nil
	c.calls++
	return nil
}

func TestTheWatchlistOfAUserIsPricedWhenItsProfitSendsQuotes(t *testing.T) {
	calls := &liveCalls{}
	var handler consumers.Handler
	for _, h := range consumers.Handlers(consumers.Deps{Live: calls}) {
		if h.EventType() == events.TypeRealtimeQuotesReceived {
			handler = h
		}
	}
	if handler == nil || handler.Name() != "watch_live_checker" {
		t.Fatalf("handler = %v", handler)
	}
	user := uuid.New()
	event := envelope(t, events.TypeRealtimeQuotesReceived, events.RealtimeQuotesPayload{UserID: user, Quotes: 3})
	if err := handler.Handle(txctx.With(t.Context(), &gorm.DB{}), event); err != nil || !calls.detached || calls.user != user ||
		calls.tenant != event.TenantID || calls.origin.CausationID.UUID != event.EventID {
		t.Errorf("calls = %+v, %v", calls, err)
	}
	// A push that kept nothing has nothing to price.
	if err := handler.Handle(t.Context(), envelope(t, events.TypeRealtimeQuotesReceived, events.RealtimeQuotesPayload{UserID: user})); err != nil ||
		calls.calls != 1 {
		t.Errorf("an empty push: %v, %d calls", err, calls.calls)
	}
	if err := handler.Handle(t.Context(), envelope(t, events.TypeRealtimeQuotesReceived, "x")); err == nil {
		t.Error("a bad payload passes")
	}
}
