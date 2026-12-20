package httpapi_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	validator "github.com/pb33f/libopenapi-validator"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/tenancy"
)

const keyToken = "b3k_key-token"

// fakeAccount plays the use cases around keys, members and tenants.
type fakeAccount struct {
	grant    app.Grant
	key      app.CreateAPIKeyInput
	member   app.CreateMemberInput
	password app.ChangePasswordInput
	tenant   app.OpenTenantInput
	removed  uuid.UUID
}

type (
	fakeKey            struct{ *fakes }
	fakeAPIKeys        struct{ *fakes }
	fakeMembers        struct{ *fakes }
	fakeChangePassword struct{ *fakes }
	fakeTenants        struct{ *fakes }
	fakeOpenTenant     struct{ *fakes }
)

func (f fakeKey) Execute(_ context.Context, token string) (app.Grant, error) {
	if token != keyToken {
		return app.Grant{}, identity.ErrNotAuthenticated
	}
	grant := f.account.grant
	grant.Identity = f.user
	return grant, nil
}

func sampleKey() identity.APIKey {
	return identity.APIKey{ID: uuid.New(), UserID: uuid.New(), Email: "ana@example.com", Name: "Sheet", Hint: "b3k_abcdefgh",
		Access: identity.ReadAccess, CreatedAt: time.Now(), ExpiresAt: time.Now()}
}
func (f fakeAPIKeys) Create(_ context.Context, in app.CreateAPIKeyInput) (identity.APIKey, string, error) {
	f.account.key = in
	return sampleKey(), "b3k_new", f.err
}
func (f fakeAPIKeys) List(context.Context, identity.Identity, identity.Page) ([]identity.APIKey, error) {
	used := sampleKey()
	used.LastUsedAt = new(time.Now())
	return []identity.APIKey{used, sampleKey()}, f.err
}
func (f fakeAPIKeys) Revoke(_ context.Context, _ identity.Identity, id uuid.UUID, _ events.Origin) error {
	f.account.removed = id
	return f.err
}
func (f fakeMembers) Create(_ context.Context, in app.CreateMemberInput) (identity.User, error) {
	f.account.member = in
	return identity.User{ID: uuid.New(), Email: in.Email, PasswordHash: "secret hash", Role: identity.RoleMember, CreatedAt: time.Now()}, f.err
}
func (f fakeMembers) List(context.Context, identity.Identity, identity.Page) ([]identity.User, error) {
	u := identity.User{ID: uuid.New(), Email: "bia@example.com", PasswordHash: "secret hash", Role: identity.RoleMember, CreatedAt: time.Now()}
	return []identity.User{u, u}, f.err
}
func (f fakeMembers) Remove(_ context.Context, _ identity.Identity, id uuid.UUID, _ events.Origin) error {
	f.account.removed = id
	return f.err
}
func (f fakeChangePassword) Execute(_ context.Context, in app.ChangePasswordInput) error {
	f.account.password = in
	return f.err
}
func (f fakeTenants) List(context.Context, uuid.NullUUID, int) ([]tenancy.Tenant, error) {
	return []tenancy.Tenant{{ID: uuid.New(), Name: "Acme", CreatedAt: time.Now()}, {ID: uuid.New(), Name: "Beta", CreatedAt: time.Now()}}, f.err
}
func (f fakeOpenTenant) Execute(_ context.Context, in app.OpenTenantInput) (app.SetUpOutput, error) {
	f.account.tenant = in
	return app.SetUpOutput{TenantID: uuid.New(), UserID: uuid.New()}, f.err
}

func withKey(r *http.Request) *http.Request {
	r.Header.Set("Authorization", "Bearer "+keyToken)
	return r
}

func TestAccountResponsesMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	const (
		key      = `{"name":"Sheet","access":"read","expires_in_days":90}`
		member   = `{"email":"bia@example.com","password":"correct horse battery"}`
		password = `{"current_password":"x","new_password":"another horse battery"}`
		tenant   = `{"tenant_name":"Beta","email":"bob@example.com","password":"correct horse battery"}`
	)
	for _, tt := range []struct {
		method, path, body string
		err                error
		status             int
		code               string
	}{
		{"GET", "/api-keys?limit=1", "", nil, 200, ""},
		{"GET", "/api-keys?limit=0", "", nil, 400, "INVALID_PARAMETER"},
		{"POST", "/api-keys", key, nil, 201, ""},
		{"POST", "/api-keys", key, identity.ErrTooManyAPIKeys, 409, "TOO_MANY_API_KEYS"},
		{"POST", "/api-keys", key, identity.ErrInvalidAPIKey, 400, "VALIDATION_FAILED"},
		{"DELETE", "/api-keys/" + entityID, "", nil, 204, ""},
		{"DELETE", "/api-keys/" + entityID, "", identity.ErrAPIKeyNotFound, 404, "NOT_FOUND"},
		{"DELETE", "/api-keys/x", "", nil, 400, "INVALID_PARAMETER"},
		{"GET", "/users", "", nil, 200, ""},
		{"GET", "/users", "", identity.ErrNotOwner, 403, "FORBIDDEN"},
		{"POST", "/users", member, nil, 201, ""},
		{"POST", "/users", member, identity.ErrEmailTaken, 409, "EMAIL_TAKEN"},
		{"DELETE", "/users/" + entityID, "", nil, 204, ""},
		{"DELETE", "/users/" + entityID, "", identity.ErrUserNotFound, 404, "NOT_FOUND"},
		{"PUT", "/password", password, nil, 204, ""},
		{"PUT", "/password", password, identity.ErrWrongPassword, 403, "WRONG_PASSWORD"},
		{"PUT", "/password", password, identity.ErrTooManyAttempts, 429, "TOO_MANY_ATTEMPTS"},
		{"GET", "/admin/tenants?limit=1", "", nil, 200, ""},
		{"POST", "/admin/tenants", tenant, nil, 201, ""},
		{"POST", "/admin/tenants", tenant, identity.ErrEmailTaken, 409, "EMAIL_TAKEN"},
	} {
		t.Run(tt.method+tt.path+tt.code, func(t *testing.T) {
			f := newFakes()
			f.err, f.user.PlatformAdmin = tt.err, true
			router := f.api(t)
			if strings.HasPrefix(tt.path, "/admin") {
				router = f.admin(t)
			}
			r, w := withSession(jsonRequest(tt.method, "/api/v1"+tt.path, tt.body)), httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != tt.status || tt.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tt.code+`"`) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
			if strings.Contains(w.Body.String(), "secret hash") {
				t.Errorf("response reveals a secret: %s", w.Body)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s", p.Message, p.Reason)
				}
			}
		})
	}
}

func TestInvalidAccountBodies(t *testing.T) {
	for path, body := range map[string]string{
		"/api-keys":  `{"name":"x","access":"admin","expires_in_days":1}`,
		"/api-keys?": `{"name":"x","access":"read","expires_in_days":366}`,
		"/api-keys#": `{"name":"x","access":"read","expires_in_days":1,"user_id":"` + entityID + `"}`,
		"/users":     `{"email":"a@b.c","password":"correct horse battery","role":"owner"}`,
		"/users?":    `{"email":"a@b.c","password":"short"}`,
	} {
		f, w := newFakes(), httptest.NewRecorder()
		f.api(t).ServeHTTP(w, withSession(jsonRequest("POST", "/api/v1"+strings.TrimSuffix(path, "#"), body)))
		if w.Code != http.StatusBadRequest || f.account.key.Name != "" || f.account.member.Email != "" {
			t.Errorf("%s %s: got %d %s", path, body, w.Code, w.Body)
		}
	}
}

func TestWhatAKeyReaches(t *testing.T) {
	read := app.Grant{KeyID: uuid.New(), RequestsPerMinute: 100}
	write, prices := read, read
	write.MayWrite, prices.MarketData = true, true
	for name, tt := range map[string]struct {
		grant        app.Grant
		method, path string
		body         string
		status       int
		code         string
	}{
		"journal":                {read, "GET", "/trades", "", 200, ""},
		"calendar":               {read, "GET", "/calendar/2026-12-18", "", 200, ""},
		"read key cannot write":  {read, "POST", "/trades/" + entityID + "/close", exit, 403, "READ_ONLY_KEY"},
		"write key":              {write, "POST", "/trades/" + entityID + "/close", exit, 200, ""},
		"prices are closed":      {write, "GET", "/assets", "", 403, "MARKET_DATA_DISABLED"},
		"options are closed":     {write, "GET", "/options/ABCDA400", "", 403, "MARKET_DATA_DISABLED"},
		"suggestions are closed": {write, "GET", "/suggestions", "", 403, "MARKET_DATA_DISABLED"},
		"no new suggestions":     {write, "POST", "/assets/ABCD4/suggestions", "", 403, "MARKET_DATA_DISABLED"},
		"prices are open":        {prices, "GET", "/assets", "", 200, ""},
		"no keys":                {write, "GET", "/api-keys", "", 401, "NOT_AUTHENTICATED"},
		"no users":               {write, "GET", "/users", "", 401, "NOT_AUTHENTICATED"},
		"no session":             {write, "GET", "/session", "", 401, "NOT_AUTHENTICATED"},
	} {
		t.Run(name, func(t *testing.T) {
			f, w := newFakes(), httptest.NewRecorder()
			f.account.grant = tt.grant
			f.api(t).ServeHTTP(w, withKey(jsonRequest(tt.method, "/api/v1"+tt.path, tt.body)))
			if w.Code != tt.status || tt.code != "" && !strings.Contains(w.Body.String(), tt.code) {
				t.Errorf("got %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
		})
	}
}

func TestAWrongKeyDoesNotFallBackToTheSession(t *testing.T) {
	for _, header := range []string{"Bearer wrong", "Bearer", "Basic " + keyToken, keyToken} {
		w, r := httptest.NewRecorder(), withSession(jsonRequest("GET", "/api/v1/trades", ""))
		r.Header.Set("Authorization", header)
		newFakes().api(t).ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%q: status = %d, want 401", header, w.Code)
		}
	}
}

func TestRequestLimits(t *testing.T) {
	f := newFakes()
	f.account.grant = app.Grant{KeyID: uuid.New(), RequestsPerMinute: 2}
	router := f.api(t)
	send := func(r *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	first := send(withKey(jsonRequest("GET", "/api/v1/trades", "")))
	if h := first.Header(); first.Code != 200 || h.Get("RateLimit-Limit") != "2" || h.Get("RateLimit-Remaining") != "1" || h.Get("RateLimit-Reset") != "60" {
		t.Errorf("first answer: %d %v", first.Code, h)
	}
	// Another key of the same user shares the limit.
	f.account.grant.KeyID = uuid.New()
	send(withKey(jsonRequest("GET", "/api/v1/trades", "")))
	third := send(withKey(jsonRequest("GET", "/api/v1/trades", "")))
	if third.Code != 429 || third.Header().Get("Retry-After") != "60" || !strings.Contains(third.Body.String(), "RATE_LIMITED") {
		t.Errorf("third answer: %d %s", third.Code, third.Body)
	}
	for i := range 601 {
		w := send(withSession(jsonRequest("GET", "/api/v1/session", "")))
		if want := map[bool]int{true: 200, false: 429}[i < 600]; w.Code != want {
			t.Fatalf("session request %d: status = %d, want %d", i+1, w.Code, want)
		}
	}
}

func TestTheLogNamesTheKeyButNotItsToken(t *testing.T) {
	var out bytes.Buffer
	f := newFakes()
	f.log = slog.New(slog.NewJSONHandler(&out, nil))
	f.account.grant = app.Grant{KeyID: uuid.New(), RequestsPerMinute: 2}
	f.api(t).ServeHTTP(httptest.NewRecorder(), withKey(jsonRequest("GET", "/api/v1/trades", "")))
	if !strings.Contains(out.String(), f.account.grant.KeyID.String()) || strings.Contains(out.String(), keyToken) {
		t.Errorf("log = %s", &out)
	}
}

func TestChangePasswordKeepsTheOwnSession(t *testing.T) {
	f := newFakes()
	f.api(t).ServeHTTP(httptest.NewRecorder(), withSession(jsonRequest("PUT", "/api/v1/password", `{"current_password":"x","new_password":"another horse battery"}`)))
	if in := f.account.password; in.SessionToken != sessionToken || in.User != f.user || in.Address == "" || in.Current != "x" {
		t.Errorf("input = %+v", in)
	}
}

func TestOnlyPlatformAdminsOpenTenants(t *testing.T) {
	f, w := newFakes(), httptest.NewRecorder()
	f.admin(t).ServeHTTP(w, withSession(jsonRequest("POST", "/api/v1/admin/tenants", `{"tenant_name":"x","email":"a@b.c","password":"correct horse battery"}`)))
	if w.Code != http.StatusForbidden || f.account.tenant.Email != "" {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}
