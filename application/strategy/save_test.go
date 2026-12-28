package strategy_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type suggestions struct {
	strategy.Suggestions
	added   []strategy.Suggestion
	tenants []uuid.UUID
	custom  int
}

func (s *suggestions) CountCustom(ctx context.Context, _ uuid.UUID, _ string, _ time.Time) (int, error) {
	if ctx.Value(inTenant{}) == nil {
		return 0, errors.New("suggestions are counted in a tenant transaction")
	}
	return s.custom, nil
}

func (s *suggestions) Add(ctx context.Context, tenantID uuid.UUID, found strategy.Suggestion) (bool, error) {
	if ctx.Value(inTenant{}) == nil {
		return false, errors.New("suggestions are added in a tenant transaction")
	}
	s.added, s.tenants = append(s.added, found), append(s.tenants, tenantID)
	return true, nil
}

func (s *suggestions) Histories(context.Context, uuid.UUID, strategy.Key) ([]strategy.History, error) {
	return nil, errors.New("a strategy built by hand has no history")
}

type recorder struct{ events []events.Event }

func (r *recorder) Record(ctx context.Context, e events.Event) error {
	if ctx.Value(inTenant{}) == nil {
		return errors.New("events are recorded in the transaction")
	}
	r.events = append(r.events, e)
	return nil
}

func TestSaveStrategy(t *testing.T) {
	volatility := 0.3
	found := &chart.Analysis{Regime: chart.Uptrend, Score: 0.75}
	store, recorded := &suggestions{}, &recorder{}
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	origin := originOf(user)
	uc := appstrategy.NewSave(&transactor{}, analyser{volatility: &volatility, chart: found}, &marketData{}, store, appstrategy.RuleSource{Settings: settingsStub{}}, recorded, clock{})
	orders := []strategy.Order{{Side: strategy.Buy, Ticker: "ABCDA40", Quantity: 200}, {Side: strategy.Sell, Ticker: "ABCDA44", Quantity: 100}}

	saved, err := uc.Execute(context.Background(), appstrategy.SaveInput{User: user, Ticker: "ABCD4", Orders: orders, Origin: origin})
	if err != nil {
		t.Fatal(err)
	}
	s := saved.Suggestion
	if saved.Units != 100 || len(store.added) != 1 || store.tenants[0] != user.TenantID || s.UserID != user.UserID ||
		s.Key.Structure != strategy.Custom || s.Idea.Structure != strategy.Custom || s.Regime != chart.Uptrend || s.Status != strategy.Open ||
		s.Legs[0].Quantity != 2 || s.Legs[1].Quantity != 1 || s.Levels.Entry != 40 || s.ProbChart != 0.75 || s.ProbTheoretical <= 0 ||
		!s.Date.Equal(session) || !s.CreatedAt.Equal(clock{}.Now()) || s.History != nil {
		t.Errorf("saved = %+v", saved)
	}
	if len(recorded.events) != 1 || recorded.events[0].Type != "strategy.suggestion.created" {
		t.Errorf("events = %+v", recorded.events)
	}

	noChart := appstrategy.NewSave(&transactor{}, analyser{}, &marketData{}, store, appstrategy.RuleSource{Settings: settingsStub{}}, recorded, clock{})
	if _, err := noChart.Execute(context.Background(), appstrategy.SaveInput{User: user, Ticker: "ABCD4", Orders: orders, Origin: origin}); !errors.Is(err, strategy.ErrNoChart) {
		t.Errorf("without a chart: %v", err)
	}
	if _, err := uc.Execute(context.Background(), appstrategy.SaveInput{User: user, Ticker: "ABCD4", Origin: origin}); !errors.Is(err, strategy.ErrInvalidLegs) {
		t.Errorf("no legs: %v", err)
	}
	store.custom = strategy.MaxCustomPerDay
	if _, err := uc.Execute(context.Background(), appstrategy.SaveInput{User: user, Ticker: "ABCD4", Orders: orders, Origin: origin}); !errors.Is(err, strategy.ErrTooManyStrategies) {
		t.Errorf("over the limit: %v", err)
	}
	if len(store.added) != 1 {
		t.Errorf("a refused strategy was saved: %d", len(store.added))
	}
}

func originOf(user identity.Identity) events.Origin {
	return events.Origin{ActorURI: identity.URI(user.UserID), CorrelationID: uuid.New()}
}
