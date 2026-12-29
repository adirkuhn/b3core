package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	validator "github.com/pb33f/libopenapi-validator"

	appalerts "github.com/adirkuhn/b3core/application/alerts"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

// fakeAlerts implements the use cases of signals and alerts.
type fakeAlerts struct {
	*fakes
	filter chart.SignalFilter
	reader identity.Identity
	saved  appalerts.SaveRuleInput
}

func (f *fakeAlerts) List(_ context.Context, user identity.Identity, filter chart.SignalFilter) ([]chart.ListedSignal, int, error) {
	f.filter, f.reader = filter, user
	level := 40.0
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	return []chart.ListedSignal{{Signal: chart.Signal{Ticker: "PETR4", Setup: chart.Setup{Name: chart.RSIEarlyBreakout, Direction: chart.Bullish,
		Date: day, Level: &level, Status: chart.SetupConfirmed, ConfirmedOn: new(day.AddDate(0, 0, 3)),
		Line: &chart.Line{From: chart.Point{Date: day.AddDate(0, 0, -30), Price: 68.234}, To: chart.Point{Date: day, Price: 51.4}}}},
		Name: "PETROBRAS PN", Close: 41, Liquidity: 1.25e9, Watched: true}}, 3, f.err
}

func (f *fakeAlerts) Get(context.Context, identity.Identity) (alerts.Rule, error) {
	return alerts.Rule{RuleInput: alerts.RuleInput{Bullish: true}, UpdatedAt: time.Now()}, f.err
}
func (f *fakeAlerts) Save(_ context.Context, in appalerts.SaveRuleInput) (alerts.Rule, error) {
	f.saved = in
	return alerts.Rule{UserID: in.User.UserID, RuleInput: in.Rule, UpdatedAt: time.Now()}, f.err
}
func (f *fakeAlerts) Remove(context.Context, identity.Identity, events.Origin) error { return f.err }

type fakeInbox struct{ *fakeAlerts }

func (f fakeInbox) List(context.Context, identity.Identity, int) (appalerts.Listed, error) {
	return appalerts.Listed{Items: []alerts.Notification{{ID: uuid.New(), Kind: alerts.Confirmed, Ticker: "PETR4", Setup: chart.RSIEarlyBreakout,
		Direction: chart.Bearish, Date: time.Now(), Level: new(38.5), ConfirmedOn: new(time.Now()), CreatedAt: time.Now(), ReadAt: new(time.Now())},
		{ID: uuid.New(), Kind: alerts.StopReached, Ticker: "PETR4", Structure: "bull_put_spread", Date: time.Now(), TradeID: uuid.New(), Level: new(500.0),
			Price: new(-520.0), CreatedAt: time.Now()},
		{ID: uuid.New(), Kind: alerts.RollDue, Ticker: "PETR4", Structure: "covered_call", Date: time.Now(), TradeID: uuid.New(), Leg: "PETRA400",
			Quantity: 900, Expiry: new(time.Now()), Level: new(1.2), Price: new(0.8), CreatedAt: time.Now()},
		{ID: uuid.New(), Kind: alerts.EntryReached, Ticker: "PETR4", Structure: "fence", Date: time.Now(), Cost: new(0.2), Level: new(0.3),
			Expiry: new(time.Now()), Source: alerts.DelayedB3, QuotedAt: new(time.Now()), CreatedAt: time.Now()}}, Unread: 2}, f.err
}
func (f fakeInbox) Previews(context.Context, identity.Identity) ([]alerts.Notification, error) {
	at := time.Date(2026, 12, 28, 15, 42, 0, 0, time.UTC)
	return []alerts.Notification{{ID: uuid.New(), Kind: alerts.Previewed, Ticker: "PETR4", Setup: chart.RSIEarlyBreakout, Direction: chart.Bullish,
		Date: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), Level: new(43.0), Price: new(41.6), Source: alerts.Profit, QuotedAt: &at, CreatedAt: at}}, f.err
}
func (f fakeInbox) MarkRead(context.Context, identity.Identity, events.Origin) (int, error) {
	return 2, f.err
}

type fakeTelegram struct{ *fakeAlerts }

func (f fakeTelegram) Status(context.Context, identity.Identity) (appalerts.TelegramStatus, error) {
	return appalerts.TelegramStatus{Available: true}, f.err
}
func (f fakeTelegram) Link(context.Context, identity.Identity, events.Origin) (appalerts.TelegramLink, error) {
	return appalerts.TelegramLink{URL: "https://t.me/b3core_bot?start=abc", ExpiresAt: time.Now()}, f.err
}
func (f fakeTelegram) Unlink(context.Context, identity.Identity, events.Origin) error { return f.err }

func TestAlertResponsesMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	const rule = `{"bullish":true,"bearish":false,"tickers":["PETR4"],"on_confirm":true,"telegram":true,"watch_levels":true,"watch_setups":false,"watch_ideas":true}`
	for _, tt := range []struct {
		method, path, body string
		err                error
		status             int
		code               string
	}{
		{"GET", "/signals?direction=bullish&status=confirmed&limit=2", "", nil, 200, ""},
		{"GET", "/signals?direction=up", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/signals?status=late", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/signals?cursor=x", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/alerts/rules", "", nil, 200, ""},
		{"GET", "/alerts/rules", "", alerts.ErrNoRule, 404, "NOT_FOUND"},
		{"PUT", "/alerts/rules", rule, nil, 200, ""},
		{"PUT", "/alerts/rules", rule, alerts.ErrInvalidRule, 400, "VALIDATION_FAILED"},
		{"PUT", "/alerts/rules", `{"bullish":true}`, nil, 400, "VALIDATION_FAILED"},
		{"PUT", "/alerts/rules", `{"bullish":true,"bearish":false,"tickers":[],"on_confirm":true,"telegram":true,"watch_levels":true,"watch_setups":true,"watch_ideas":true,"user_id":"x"}`, nil, 400, "MALFORMED_BODY"},
		{"DELETE", "/alerts/rules", "", nil, 204, ""},
		{"DELETE", "/alerts/rules", "", alerts.ErrNoRule, 404, "NOT_FOUND"},
		{"GET", "/notifications?limit=10", "", nil, 200, ""},
		{"POST", "/notifications/read", "", nil, 200, ""},
		{"GET", "/notifications/telegram", "", nil, 200, ""},
		{"POST", "/notifications/telegram/link", "", nil, 201, ""},
		{"POST", "/notifications/telegram/link", "", alerts.ErrTelegramUnavailable, 409, "TELEGRAM_NOT_CONFIGURED"},
		{"DELETE", "/notifications/telegram", "", nil, 204, ""},
		{"DELETE", "/notifications/telegram", "", alerts.ErrNotLinked, 404, "NOT_FOUND"},
	} {
		t.Run(tt.method+tt.path+tt.code, func(t *testing.T) {
			f := newFakes()
			f.err = tt.err
			r, w := withSession(jsonRequest(tt.method, "/api/v1"+tt.path, tt.body)), httptest.NewRecorder()
			f.api(t).ServeHTTP(w, r)
			if w.Code != tt.status || tt.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tt.code+`"`) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s", p.Message, p.Reason)
				}
			}
		})
	}
}

func TestSignalsShowTheDistanceToTheLevel(t *testing.T) {
	f := newFakes()
	r, w := withSession(jsonRequest("GET", "/api/v1/signals?direction=bearish&cursor=1", "")), httptest.NewRecorder()
	f.api(t).ServeHTTP(w, r)
	for _, want := range []string{`"distance":0.025`, `"confirmed_on":"2026-12-21"`, `"value":68.23`, `"next_cursor":"2"`, `"name":"PETROBRAS PN"`,
		`"watched":true`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("body %s lacks %s", w.Body, want)
		}
	}
	if f.alerts.filter.Direction != chart.Bearish || f.alerts.filter.Offset != 1 || f.alerts.filter.Setup != "" || f.alerts.reader != f.user {
		t.Errorf("filter = %+v", f.alerts.filter)
	}
}

func TestTheRuleComesFromTheBodyAndTheUserFromTheSession(t *testing.T) {
	f := newFakes()
	body := `{"bullish":false,"bearish":true,"tickers":["VALE3"],"on_confirm":false,"telegram":true,"watch_levels":false,"watch_setups":true,"watch_ideas":false}`
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("PUT", "/api/v1/alerts/rules", body)))
	in := f.alerts.saved
	if w.Code != 200 || in.User.UserID != f.user.UserID || in.Rule.Bullish || !in.Rule.Bearish || in.Rule.Tickers[0] != "VALE3" || !in.Rule.Telegram || in.Rule.WatchLevels || !in.Rule.WatchSetups || in.Rule.WatchIdeas ||
		in.Origin.ActorURI == "" || !in.Rule.Journal {
		t.Errorf("got %d, input %+v", w.Code, in)
	}
	w = httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("PUT", "/api/v1/alerts/rules", strings.Replace(body, "}", `,"journal":false}`, 1))))
	if w.Code != 200 || f.alerts.saved.Rule.Journal {
		t.Errorf("journal off: %d, %+v", w.Code, f.alerts.saved.Rule)
	}
}

// A link for Telegram needs a session: an API key cannot tie a chat to the user.
func TestTelegramLinksNeedASession(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withKey(jsonRequest("POST", "/api/v1/notifications/telegram/link", "")))
	if w.Code != 401 {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

func TestOtherOriginsCannotChangeAlerts(t *testing.T) {
	for _, r := range []*http.Request{
		jsonRequest("PUT", "/api/v1/alerts/rules", `{"bullish":true,"bearish":true,"tickers":[],"on_confirm":true,"telegram":true,"watch_levels":true,"watch_setups":true,"watch_ideas":true}`),
		jsonRequest("DELETE", "/api/v1/alerts/rules", ""),
		jsonRequest("POST", "/api/v1/notifications/read", ""),
		jsonRequest("POST", "/api/v1/notifications/telegram/link", ""),
		jsonRequest("DELETE", "/api/v1/notifications/telegram", ""),
	} {
		f := newFakes()
		r = withSession(r)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		w := httptest.NewRecorder()
		f.api(t).ServeHTTP(w, r)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "CROSS_ORIGIN") || f.alerts.saved.Origin.ActorURI != "" {
			t.Errorf("%s %s: got %d %s", r.Method, r.URL, w.Code, w.Body)
		}
	}
}
