package httpapi_test

import (
	"context"
	"errors"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	validator "github.com/pb33f/libopenapi-validator"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	app "github.com/adirkuhn/b3core/application/identity"
	appportfolio "github.com/adirkuhn/b3core/application/portfolio"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/tenancy"
	httpapi "github.com/adirkuhn/b3core/infrastructure/http"
	"github.com/adirkuhn/b3core/infrastructure/ratelimit"
)

const sessionToken = "session-token"

// fakes implements the use cases and keeps their inputs.
type fakes struct {
	err    error
	log    *slog.Logger
	user   identity.Identity
	logIn  app.LogInInput
	logOut app.LogOutInput
	setUp  app.SetUpInput

	account     fakeAccount
	market      fakeMarket
	desk        fakeDesk
	useCaseErr  error
	exchanged   []string
	googleLogIn app.GoogleInput
	googleLink  app.LinkGoogleInput
	imported    appportfolio.ImportInput
	screened    appfundamentals.ScreenInput
	alerts      fakeAlerts
	swing       fakeSwing
	watch       fakeWatchlist
	realtime    fakeRealtime
	quotes      fakeQuotes
	previewed   appstrategy.PreviewInput
}

func newFakes() *fakes {
	return &fakes{log: slog.New(slog.DiscardHandler), user: identity.Identity{UserID: uuid.New(), TenantID: uuid.New(), Email: "ana@example.com", Role: identity.RoleOwner}}
}

type (
	fakeLogIn        struct{ *fakes }
	fakeLogOut       struct{ *fakes }
	fakeAuthenticate struct{ *fakes }
	fakeSetUp        struct{ *fakes }
)

func (f fakeLogIn) Execute(_ context.Context, in app.LogInInput) (app.LogInOutput, error) {
	f.logIn = in
	return app.LogInOutput{Token: sessionToken, ExpiresAt: time.Now().Add(time.Hour)}, f.err
}
func (f fakeLogOut) Execute(_ context.Context, in app.LogOutInput) error {
	f.logOut = in
	return f.err
}
func (f fakeAuthenticate) Execute(_ context.Context, token string) (identity.Identity, error) {
	if token != sessionToken {
		return identity.Identity{}, identity.ErrNotAuthenticated
	}
	return f.user, nil
}
func (f fakeSetUp) Execute(_ context.Context, in app.SetUpInput) (app.SetUpOutput, error) {
	f.setUp = in
	return app.SetUpOutput{TenantID: uuid.New(), UserID: uuid.New()}, f.err
}

func base() httpapi.Base {
	return httpapi.Base{Database: up, Log: slog.New(slog.DiscardHandler), TrustedProxies: []string{"10.0.0.0/8"}}
}

func (f *fakes) api(t *testing.T) *gin.Engine {
	t.Helper()
	b := base()
	b.Log = f.log
	router, err := httpapi.NewAPIRouter(httpapi.API{Base: b, LogIn: fakeLogIn{f}, LogOut: fakeLogOut{f}, Authenticate: fakeAuthenticate{f},
		AuthenticateKey: fakeKey{f}, Limiter: ratelimit.NewRequests(time.Now), APIKeys: fakeAPIKeys{f}, Members: fakeMembers{f}, ChangePassword: fakeChangePassword{f},
		Google: f, LogInWithGoogle: fakeGoogleLogIn{f}, LinkGoogle: fakeGoogleLink{f},
		Market: &f.market, AnalyseAsset: fakeAnalyse{&f.market}, ReadGamma: fakeGamma{&f.market},
		SuggestStrategies: fakeSuggest{&f.desk}, MarketIdeas: fakeIdeas{&f.desk}, EvaluateStrategy: fakeEvaluate{&f.desk}, SimulateExit: fakeExit{&f.desk}, RateTrades: fakeRateTrades{&f.desk}, FarPuts: fakeFarPuts{&f.desk}, StrategyHistory: fakeHistory{&f.desk}, SaveStrategy: fakeSave{&f.desk}, IgnoreSuggestion: fakeIgnore{&f.desk}, Suggestions: fakeSuggestions{&f.desk},
		OpenTrade: fakeOpenTrade{&f.desk}, CloseTrade: fakeCloseTrade{&f.desk}, Trades: fakeTrades{&f.desk},
		AdjustTrade: fakeAdjust{&f.desk}, PlanTrade: fakePlan{&f.desk}, CloseLeg: fakeCloseLeg{&f.desk}, ReopenLeg: fakeReopen{&f.desk}, Backtest: fakeBacktest{&f.desk}, BacktestHistory: fakeBacktestHistory{&f.desk},
		Portfolio: fakePortfolio{f}, ImportPortfolio: fakeImport{f}, DeletePortfolioImport: fakeDeleteImport{f}, Screener: fakeScreener{f},
		SwingIdeas: f.swingFakes(), Signals: f.alertFakes(), AlertRules: f.alertFakes(), Notifications: fakeInbox{f.alertFakes()}, Telegram: fakeTelegram{f.alertFakes()},
		Watchlist: f.watchFakes(), RealtimePush: &f.realtime, RealtimeTickers: followed{&f.quotes}, RealtimePushQuotes: &f.quotes, RealtimeQuotes: &f.quotes, RealtimeLiveChain: liveChain{&f.quotes}, RealtimeIdeas: liveIdeas{&f.quotes}, RealtimeFocus: focus{&f.quotes}, RealtimeBars: realtimeBars{&f.realtime},
		StrategyCatalog: fakeCatalog{&adminFakes{}}, PreviewStrategy: fakePreview{f}})
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func (f *fakes) watchFakes() *fakeWatchlist {
	f.watch.fakes = f
	return &f.watch
}

func (f *fakes) swingFakes() *fakeSwing {
	f.swing.fakes = f
	return &f.swing
}

func (f *fakes) alertFakes() *fakeAlerts {
	f.alerts.fakes = f
	return &f.alerts
}

func (f *fakes) admin(t *testing.T) *gin.Engine {
	t.Helper()
	router, err := httpapi.NewAdminRouter(httpapi.Admin{Base: base(), SetUp: fakeSetUp{f}, Authenticate: fakeAuthenticate{f}, Tenants: fakeTenants{f}, OpenTenant: fakeOpenTenant{f}})
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func jsonRequest(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func withSession(r *http.Request) *http.Request {
	r.AddCookie(&http.Cookie{Name: "__Host-session", Value: sessionToken})
	return r
}

const (
	logInBody = `{"email":"ana@example.com","password":"correct horse"}`
	setUpBody = `{"token":"t","tenant_name":"Acme","email":"ana@example.com","password":"correct horse battery"}`
)

func TestIdentityResponsesMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	f := newFakes()
	failing := func(err error) *fakes { f := newFakes(); f.err = err; return f }
	for name, tt := range map[string]struct {
		router  *gin.Engine
		request *http.Request
		status  int
		code    string
	}{
		"log in":             {f.api(t), jsonRequest("POST", "/api/v1/session", logInBody), 201, ""},
		"wrong credentials":  {failing(identity.ErrInvalidCredentials).api(t), jsonRequest("POST", "/api/v1/session", logInBody), 401, "INVALID_CREDENTIALS"},
		"too many attempts":  {failing(identity.ErrTooManyAttempts).api(t), jsonRequest("POST", "/api/v1/session", logInBody), 429, "TOO_MANY_ATTEMPTS"},
		"log in fails":       {failing(errors.New("secret cause")).api(t), jsonRequest("POST", "/api/v1/session", logInBody), 500, "INTERNAL_ERROR"},
		"session":            {f.api(t), withSession(jsonRequest("GET", "/api/v1/session", "")), 200, ""},
		"no session":         {f.api(t), jsonRequest("GET", "/api/v1/session", ""), 401, "NOT_AUTHENTICATED"},
		"log out":            {f.api(t), withSession(jsonRequest("DELETE", "/api/v1/session", "")), 204, ""},
		"log out anonymous":  {f.api(t), jsonRequest("DELETE", "/api/v1/session", ""), 401, "NOT_AUTHENTICATED"},
		"set up":             {f.admin(t), jsonRequest("POST", "/api/v1/setup", setUpBody), 201, ""},
		"set up refused":     {failing(identity.ErrSetupRefused).admin(t), jsonRequest("POST", "/api/v1/setup", setUpBody), 403, "SETUP_REFUSED"},
		"set up bad email":   {failing(identity.ErrInvalidEmail).admin(t), jsonRequest("POST", "/api/v1/setup", setUpBody), 400, "VALIDATION_FAILED"},
		"set up bad tenant":  {failing(tenancy.ErrInvalidName).admin(t), jsonRequest("POST", "/api/v1/setup", setUpBody), 400, "VALIDATION_FAILED"},
		"set up weak secret": {failing(identity.ErrInvalidPassword).admin(t), jsonRequest("POST", "/api/v1/setup", setUpBody), 400, "VALIDATION_FAILED"},
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tt.router.ServeHTTP(w, tt.request)
			if w.Code != tt.status || tt.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tt.code+`"`) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
			if strings.Contains(w.Body.String(), "secret cause") || strings.Contains(w.Body.String(), sessionToken) {
				t.Errorf("response reveals a secret: %s", w.Body)
			}
			if ok, problems := v.ValidateHttpResponse(tt.request, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s", p.Message, p.Reason)
				}
			}
		})
	}
}

func TestInvalidBodiesAreRefused(t *testing.T) {
	for name, body := range map[string]string{
		"not JSON":       `x`,
		"empty":          ``,
		"unknown field":  `{"email":"a@b.c","password":"x","admin":true}`,
		"missing field":  `{"email":"a@b.c"}`,
		"too long":       `{"email":"a@b.c","password":"` + strings.Repeat("x", 513) + `"}`,
		"too large":      `{"email":"a@b.c","password":"` + strings.Repeat("x", 100_000) + `"}`,
		"two documents":  logInBody + logInBody,
		"not an object":  `[]`,
		"null character": `{"email":"a@b.c","password":null}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakes()
			r := jsonRequest("POST", "/api/v1/session", body)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			f.api(t).ServeHTTP(w, r)
			if w.Code != http.StatusBadRequest || f.logIn.Email != "" {
				t.Errorf("got %d %s, input = %+v", w.Code, w.Body, f.logIn)
			}
		})
	}
	f := newFakes()
	r := jsonRequest("POST", "/api/v1/session", logInBody)
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	if f.api(t).ServeHTTP(w, r); w.Code != http.StatusBadRequest {
		t.Errorf("text/plain: status = %d, want 400", w.Code)
	}
}

func TestLogInSetsAProtectedCookie(t *testing.T) {
	w := httptest.NewRecorder()
	newFakes().api(t).ServeHTTP(w, jsonRequest("POST", "/api/v1/session", logInBody))
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %v", cookies)
	}
	c := cookies[0]
	if c.Name != "__Host-session" || c.Value != sessionToken || !c.HttpOnly || !c.Secure || c.Path != "/" || c.Domain != "" ||
		c.SameSite != http.SameSiteLaxMode || c.MaxAge <= 0 {
		t.Errorf("cookie = %+v", c)
	}
}

func TestLogOutEndsTheSession(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("DELETE", "/api/v1/session", "")))
	if f.logOut.Token != sessionToken || f.logOut.Identity != f.user || f.logOut.CorrelationID == uuid.Nil {
		t.Errorf("input = %+v", f.logOut)
	}
	if c := w.Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 {
		t.Errorf("cookie was not deleted: %v", c)
	}
}

func TestOtherOriginsCannotChangeData(t *testing.T) {
	f := newFakes()
	for _, r := range []*http.Request{
		jsonRequest("POST", "/api/v1/session", logInBody), withSession(jsonRequest("DELETE", "/api/v1/session", "")),
	} {
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		w := httptest.NewRecorder()
		f.api(t).ServeHTTP(w, r)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "CROSS_ORIGIN") {
			t.Errorf("%s: got %d %s", r.Method, w.Code, w.Body)
		}
	}
	if f.logIn.Email != "" || f.logOut.Token != "" {
		t.Error("the request was executed")
	}
}

func TestForwardedAddressNeedsATrustedProxy(t *testing.T) {
	for remote, want := range map[string]string{"10.1.2.3:1": "203.0.113.9", "198.51.100.1:1": "198.51.100.1"} {
		f := newFakes()
		r := jsonRequest("POST", "/api/v1/session", logInBody)
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-For", "203.0.113.9")
		f.api(t).ServeHTTP(httptest.NewRecorder(), r)
		if f.logIn.Address != want {
			t.Errorf("from %s: address = %q, want %q", remote, f.logIn.Address, want)
		}
	}
}
