package httpapi_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	validator "github.com/pb33f/libopenapi-validator"

	app "github.com/adirkuhn/b3core/application/identity"
	apprealtime "github.com/adirkuhn/b3core/application/realtime"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/realtime"
)

type fakeRealtime struct {
	push apprealtime.PushInput
	user identity.Identity
	err  error
}

func (f *fakeRealtime) Execute(_ context.Context, in apprealtime.PushInput) (apprealtime.Pushed, error) {
	f.push = in
	return apprealtime.Pushed{Stored: len(in.Bars), Notifications: 1}, f.err
}

type realtimeTickers struct{ *fakeRealtime }

func (f realtimeTickers) Execute(_ context.Context, user identity.Identity) ([]string, error) {
	f.user = user
	return []string{"PETR4", "VALE3"}, f.err
}

type realtimeBars struct{ *fakeRealtime }

func (f realtimeBars) Execute(_ context.Context, user identity.Identity, ticker string) ([]realtime.Bar, error) {
	f.user = user
	return []realtime.Bar{{Ticker: ticker, At: time.Date(2026, 12, 22, 13, 5, 0, 0, time.UTC), Open: 30, High: 30.2, Low: 29.8, Close: 30.1, Volume: 10}}, f.err
}

const pushed = `{"bars":[{"ticker":"PETR4","at":"2026-12-22T13:05:00Z","open":30.1,"high":30.2,"low":29.8,"close":29.9,"volume":125300}]}`

func TestARealtimeKeyOnlySendsBars(t *testing.T) {
	mt5 := app.Grant{KeyID: uuid.New(), Realtime: true, RequestsPerMinute: 100, Identity: identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}}
	write := app.Grant{KeyID: uuid.New(), MayWrite: true, MarketData: true, RequestsPerMinute: 100}
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for name, tt := range map[string]struct {
		grant        *app.Grant
		method, path string
		body         string
		status       int
		code         string
	}{
		"push":                  {&mt5, "POST", "/realtime/bars", pushed, 200, ""},
		"tickers":               {&mt5, "GET", "/realtime/tickers", "", 200, ""},
		"nothing else":          {&mt5, "GET", "/trades", "", 403, "REALTIME_KEY"},
		"not the watchlist":     {&mt5, "PUT", "/watchlist/PETR4", `{}`, 403, "REALTIME_KEY"},
		"not its own bars":      {&mt5, "GET", "/realtime/PETR4", "", 403, "REALTIME_KEY"},
		"a write key":           {&write, "POST", "/realtime/bars", pushed, 403, "REALTIME_KEY_REQUIRED"},
		"a session":             {nil, "POST", "/realtime/bars", pushed, 403, "REALTIME_KEY_REQUIRED"},
		"bars of a session":     {nil, "GET", "/realtime/PETR4", "", 200, ""},
		"bars of a write key":   {&write, "GET", "/realtime/PETR4", "", 200, ""},
		"tickers of a session":  {nil, "GET", "/realtime/tickers", "", 200, ""},
		"bad ticker":            {nil, "GET", "/realtime/petr4", "", 400, "INVALID_PARAMETER"},
		"no bars":               {&mt5, "POST", "/realtime/bars", `{"bars":[]}`, 400, "VALIDATION_FAILED"},
		"unknown field":         {&mt5, "POST", "/realtime/bars", `{"bars":[],"user_id":"x"}`, 400, "MALFORMED_BODY"},
		"a negative price":      {&mt5, "POST", "/realtime/bars", strings.Replace(pushed, `"low":29.8`, `"low":-1`, 1), 400, "VALIDATION_FAILED"},
		"a ticker that is none": {&mt5, "POST", "/realtime/bars", strings.Replace(pushed, "PETR4", "petr4", 1), 400, "VALIDATION_FAILED"},
	} {
		t.Run(name, func(t *testing.T) {
			f, w := newFakes(), httptest.NewRecorder()
			r := jsonRequest(tt.method, "/api/v1"+tt.path, tt.body)
			if tt.grant != nil {
				f.account.grant = *tt.grant
				withKey(r)
			} else {
				withSession(r)
			}
			f.api(t).ServeHTTP(w, r)
			if w.Code != tt.status || tt.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tt.code+`"`) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s %s", p.Message, p.Reason, w.Body)
				}
			}
		})
	}
}

func TestBarsComeFromTheKeyOnceAMinute(t *testing.T) {
	f := newFakes()
	mt5 := app.Grant{KeyID: uuid.New(), Realtime: true, RequestsPerMinute: 100, Identity: identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}}
	f.account.grant = mt5
	api := f.api(t)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, withKey(jsonRequest("POST", "/api/v1/realtime/bars", pushed)))
	in := f.realtime.push
	if w.Code != 200 || in.User != f.user || in.KeyID != mt5.KeyID || len(in.Bars) != 1 || in.Bars[0].Volume != 125300 ||
		!in.Bars[0].At.Equal(time.Date(2026, 12, 22, 13, 5, 0, 0, time.UTC)) || in.Origin.ActorURI == "" {
		t.Fatalf("got %d %s, input %+v", w.Code, w.Body, in)
	}
	w = httptest.NewRecorder()
	api.ServeHTTP(w, withKey(jsonRequest("POST", "/api/v1/realtime/bars", pushed)))
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Errorf("a second push in the minute: %d %s", w.Code, w.Body)
	}
	f.realtime.err = realtime.ErrInvalid
	other := newFakes()
	other.account.grant = mt5
	other.realtime.err = realtime.ErrInvalid
	w = httptest.NewRecorder()
	other.api(t).ServeHTTP(w, withKey(jsonRequest("POST", "/api/v1/realtime/bars", pushed)))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "INVALID_BARS") {
		t.Errorf("invalid bars: %d %s", w.Code, w.Body)
	}
}
