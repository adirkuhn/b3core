package strategy_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	appmarket "github.com/adirkuhn/b3core/application/market"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type settingsStub struct{ settings.Repository }

// earlyAnalyser analyses the first of the sessions of pastPrices.
type earlyAnalyser struct{ analyser }

func (a earlyAnalyser) Execute(ctx context.Context, ticker string, date time.Time) (appmarket.Analysis, error) {
	got, err := a.analyser.Execute(ctx, ticker, date)
	got.Date = calendar.Date(2026, 12, 16)
	return got, err
}

func (settingsStub) All(context.Context) (map[string]string, error) { return map[string]string{}, nil }

func TestBacktestNeedsLaterSessions(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	uc := appstrategy.NewBacktest(&transactor{}, analyser{}, &pastPrices{}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{}, nil)
	for _, date := range []time.Time{session, calendar.Date(2026, 12, 25)} {
		if _, err := uc.Execute(context.Background(), appstrategy.BacktestInput{User: user, Ticker: "ABCD4", Date: date}); !errors.Is(err, strategy.ErrNoLaterSessions) {
			t.Errorf("%s: %v", date.Format(time.DateOnly), err)
		}
	}
}

func TestBacktestWithoutAChartHasNoIdeas(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	got, err := appstrategy.NewBacktest(&transactor{}, earlyAnalyser{}, &pastPrices{}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{}, nil).
		Execute(context.Background(), appstrategy.BacktestInput{User: user, Ticker: "ABCD4", Date: calendar.Date(2026, 12, 16)})
	if err != nil || got.Ticker != "ABCD4" || !got.Date.Equal(calendar.Date(2026, 12, 16)) || len(got.Ideas) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}
