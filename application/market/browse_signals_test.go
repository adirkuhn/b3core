package market_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/watch"
)

// listedSignals keeps the signals, the settings and the watchlist of a user,
// each read only in the transaction of its tenant.
type listedSignals struct {
	scanned
	tenant  uuid.UUID
	asked   chart.SignalFilter
	values  map[string]string
	watched []watch.Item
}

func (l *listedSignals) WithTenant(ctx context.Context, id uuid.UUID, fn func(context.Context) error) error {
	l.tenant = id
	defer func() { l.tenant = uuid.Nil }()
	return fn(ctx)
}

func (l *listedSignals) List(_ context.Context, f chart.SignalFilter) ([]chart.ListedSignal, int, error) {
	if l.tenant != settings.SystemTenant {
		return nil, 0, errors.New("signals belong to the system tenant")
	}
	l.asked = f
	return []chart.ListedSignal{{Name: "PETROBRAS PN"}}, 1, nil
}

type settingsOf struct{ l *listedSignals }

func (s settingsOf) All(context.Context) (map[string]string, error) {
	if s.l.tenant != settings.SystemTenant {
		return nil, errors.New("settings belong to the system tenant")
	}
	return s.l.values, nil
}
func (settingsOf) Save(context.Context, settings.Definition, string) error { return nil }
func (settingsOf) Delete(context.Context, string) (bool, error)            { return false, nil }

type watchedBy struct {
	l    *listedSignals
	user identity.Identity
}

func (w watchedBy) List(_ context.Context, user uuid.UUID) ([]watch.Item, error) {
	if w.l.tenant != w.user.TenantID || user != w.user.UserID {
		return nil, errors.New("the watchlist belongs to the user, in its tenant")
	}
	return w.l.watched, nil
}

var reader = identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}

// The list covers the ten sessions up to today, which the latest session can
// still confirm.
func TestBrowseSignalsCoversTheLastTenSessions(t *testing.T) {
	l := &listedSignals{}
	uc := app.NewBrowseSignals(l, l, settingsOf{l}, watchedBy{l, reader}, l)
	got, total, err := uc.List(t.Context(), reader, chart.SignalFilter{Direction: chart.Bullish, Limit: 20})
	if err != nil || total != 1 || len(got) != 1 {
		t.Fatalf("List() = %+v, %d, %v", got, total, err)
	}
	// The world clock says Tuesday 22 December 2026; ten sessions before is the 8th.
	if want := calendar.Date(2026, 12, 8); !l.asked.Since.Equal(want) || l.asked.Direction != chart.Bullish || l.asked.Limit != 20 {
		t.Errorf("asked %+v, want since %v", l.asked, want)
	}
}

func TestTheSignalsAreOfTheMostTradedStocksAndTheWatchedOnesFirst(t *testing.T) {
	l := &listedSignals{watched: []watch.Item{{Ticker: "VALE3"}, {Ticker: "ABCD3"}}}
	uc := app.NewBrowseSignals(l, l, settingsOf{l}, watchedBy{l, reader}, l)
	if _, _, err := uc.List(t.Context(), reader, chart.SignalFilter{Limit: 20}); err != nil {
		t.Fatal(err)
	}
	if l.asked.Top != 50 || !slices.Equal(l.asked.First, []string{"ABCD3", "VALE3"}) {
		t.Errorf("asked %+v, want the top 50 by default and the watchlist", l.asked)
	}
	l.values = map[string]string{settings.SignalsTopShares: "20"}
	if _, _, err := uc.List(t.Context(), reader, chart.SignalFilter{Limit: 20}); err != nil || l.asked.Top != 20 {
		t.Errorf("an admin sets the top: %+v %v", l.asked, err)
	}
}
