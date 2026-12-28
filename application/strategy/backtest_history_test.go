package strategy_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	appmarket "github.com/adirkuhn/b3core/application/market"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// datedAnalyser analyses the session asked for, without a chart, and notes it.
type datedAnalyser struct {
	mu    sync.Mutex
	asked []time.Time
}

func (a *datedAnalyser) Execute(_ context.Context, ticker string, date time.Time) (appmarket.Analysis, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, date)
	return appmarket.Analysis{Ticker: ticker, Date: date, Close: 40}, nil
}

// listedPrices has options on a number of sessions before the clock's.
type listedPrices struct {
	pastPrices
	sessions int
}

func (p *listedPrices) OptionSessions(context.Context, string) ([]time.Time, error) {
	dates := []time.Time{calendar.PreviousSession(session)}
	for len(dates) < p.sessions {
		dates = append([]time.Time{calendar.PreviousSession(dates[0])}, dates...)
	}
	return dates, nil
}

func TestBacktestHistoryEntersOnceAWeek(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	for _, tt := range []struct{ sessions, step, entries int }{
		{30, 5, 5},
		// A long history takes fewer entries, over all of it.
		{2000, 8, 249},
	} {
		a := &datedAnalyser{}
		data := &listedPrices{sessions: tt.sessions}
		got, err := appstrategy.NewBacktestHistory(&transactor{}, a, data, appstrategy.RuleSource{Settings: settingsStub{}}, clock{}, nil).Execute(context.Background(),
			appstrategy.HistoryInput{User: user, Ticker: "ABCD4", Structure: strategy.BullPutSpread})
		if err != nil {
			t.Fatal(err)
		}
		dates, _ := data.OptionSessions(context.Background(), "ABCD4")
		slices.SortFunc(a.asked, time.Time.Compare)
		// The last session has none after it to follow, so it is not asked.
		if got.Step != tt.step || len(a.asked) != tt.entries || !a.asked[len(a.asked)-1].Equal(dates[len(dates)-1-tt.step]) {
			t.Errorf("%d sessions: step %d, asked %d up to %s", tt.sessions, got.Step, len(a.asked), a.asked[len(a.asked)-1].Format(time.DateOnly))
		}
		if got.From == nil || !got.From.Equal(dates[0]) || got.Structure != strategy.BullPutSpread || len(got.Entries) != 0 || got.Tally.Runs != 0 {
			t.Errorf("got %+v", got)
		}
	}
}

// ratingsStub rates every company with an error or as unknown.
type ratingsStub struct {
	err   error
	asked *[]string
}

func (r ratingsStub) Execute(context.Context, appfundamentals.ScreenInput) (appfundamentals.Screened, error) {
	return appfundamentals.Screened{}, r.err
}

func (r ratingsStub) Company(_ context.Context, _ identity.Identity, ticker string) (appfundamentals.Detail, error) {
	*r.asked = append(*r.asked, ticker)
	return appfundamentals.Detail{}, r.err
}

func TestBacktestHistoryRatesTheCompany(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	for _, tt := range []struct {
		err  error
		fail bool
	}{{fundamentals.ErrUnknownCompany, false}, {errors.New("down"), true}} {
		var asked []string
		_, err := appstrategy.NewBacktestHistory(&transactor{}, &datedAnalyser{}, &listedPrices{sessions: 10}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{},
			ratingsStub{tt.err, &asked}).Execute(context.Background(), appstrategy.HistoryInput{User: user, Ticker: "ABCD4", Structure: strategy.ShortPut})
		if (err != nil) != tt.fail || !slices.Equal(asked, []string{"ABCD4"}) {
			t.Errorf("%v: err %v, asked %v", tt.err, err, asked)
		}
	}
}

// panickingAnalyser fails as a bug in the engine would.
type panickingAnalyser struct{}

func (panickingAnalyser) Execute(context.Context, string, time.Time) (appmarket.Analysis, error) {
	panic("index out of range")
}

// A panic in a worker is not caught by the recovery of the request, so it
// would end the process: it becomes the error of the backtest.
func TestBacktestHistoryTurnsAPanicIntoAnError(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	_, err := appstrategy.NewBacktestHistory(&transactor{}, panickingAnalyser{}, &listedPrices{sessions: 30}, appstrategy.RuleSource{Settings: settingsStub{}}, clock{}, nil).
		Execute(context.Background(), appstrategy.HistoryInput{User: user, Ticker: "ABCD4", Structure: strategy.BullPutSpread})
	if err == nil || !strings.Contains(err.Error(), "index out of range") {
		t.Errorf("err = %v", err)
	}
}
