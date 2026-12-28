package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	validator "github.com/pb33f/libopenapi-validator"

	"github.com/adirkuhn/b3core/application/observability"
	appsettings "github.com/adirkuhn/b3core/application/settings"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	domain "github.com/adirkuhn/b3core/domain/observability"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	httpapi "github.com/adirkuhn/b3core/infrastructure/http"
)

const adminID = "0197a3c2-7b1e-7c44-9d35-2f6a8e1b4c90"

// adminFakes implements what the admin routes need.
type adminFakes struct {
	jobs       fakeJobs
	err        error
	tenant     uuid.UUID
	changed    appsettings.ChangeSettingInput
	reset      appsettings.ResetSettingInput
	retried    observability.DeadLetterInput
	archived   observability.DeadLetterInput
	events     observability.EventFilter
	deadLetter observability.DeadLetterFilter
	configured appstrategy.ConfigureStrategyInput
	resetOne   appstrategy.ResetStrategyInput
	built      appstrategy.CustomStrategyInput
	builtKey   strategy.Structure
	deleted    strategy.Structure
}

type (
	fakeList    struct{ *adminFakes }
	fakeChange  struct{ *adminFakes }
	fakeReset   struct{ *adminFakes }
	fakeRetry   struct{ *adminFakes }
	fakeArchive struct{ *adminFakes }
)

func (f fakeList) Execute(context.Context) ([]appsettings.Setting, error) {
	defs := settings.Definitions()
	return []appsettings.Setting{{Definition: defs[0], IsSet: true, Value: "https://x.example"}, {Definition: defs[2], IsSet: true}}, f.err
}
func (f fakeChange) Execute(_ context.Context, in appsettings.ChangeSettingInput) error {
	f.changed = in
	return f.err
}
func (f fakeReset) Execute(_ context.Context, in appsettings.ResetSettingInput) error {
	f.reset = in
	return f.err
}
func (f fakeRetry) Execute(_ context.Context, in observability.DeadLetterInput) error {
	f.retried = in
	return f.err
}
func (f fakeArchive) Execute(_ context.Context, in observability.DeadLetterInput) error {
	f.archived = in
	return f.err
}

func sampleEvent() observability.Event {
	return observability.Event{ID: uuid.New(), Type: "a.b.c", TenantID: uuid.New(), EntityURI: "urn:b3lab:x:1",
		ActorURI: "urn:b3lab:system", CorrelationID: uuid.New(), OccurredAt: time.Now(), Delivery: "pending"}
}

func (f *adminFakes) Events(_ context.Context, filter observability.EventFilter) (observability.Page[observability.Event], error) {
	f.events = filter
	return observability.Page[observability.Event]{Items: []observability.Event{sampleEvent()}, NextCursor: "next"}, f.err
}
func (f *adminFakes) Event(context.Context, uuid.UUID) (observability.EventDetail, error) {
	return observability.EventDetail{Event: sampleEvent(), Payload: json.RawMessage(`{"a":1}`)}, f.err
}
func (f *adminFakes) Outbox(context.Context) (observability.OutboxSummary, error) {
	return observability.OutboxSummary{Pending: 1}, f.err
}
func (f *adminFakes) DeadLetters(_ context.Context, filter observability.DeadLetterFilter) (observability.Page[observability.DeadLetter], error) {
	f.deadLetter = filter
	return observability.Page[observability.DeadLetter]{Items: []observability.DeadLetter{{ID: uuid.New(), EventID: uuid.New(),
		EventType: "a.b.c", TenantID: uuid.New(), EntityURI: "urn:b3lab:x:1", Source: "relay", Reason: "r", Attempts: 1,
		Status: "open", CreatedAt: time.Now()}}}, f.err
}
func (f *adminFakes) DeadLetterTenant(context.Context, uuid.UUID) (uuid.UUID, error) {
	return f.tenant, f.err
}

func adminRouter(t *testing.T, user *fakes, f *adminFakes) http.Handler {
	t.Helper()
	router, err := httpapi.NewAdminRouter(httpapi.Admin{
		Base: base(), SetUp: fakeSetUp{user}, Authenticate: fakeAuthenticate{user}, Queries: f,
		ListSettings: fakeList{f}, ChangeSetting: fakeChange{f}, ResetSetting: fakeReset{f},
		Strategies: fakeCatalog{f}, ConfigureStrategy: fakeConfigure{f}, ResetStrategy: fakeResetStrategy{f},
		CreateCustomStrategy: fakeCreateCustom{f}, ChangeCustomStrategy: fakeChangeCustom{f}, DeleteCustomStrategy: fakeDeleteCustom{f},
		RetryDeadLetter: fakeRetry{f}, ArchiveDeadLetter: fakeArchive{f},
		Jobs: &f.jobs, RequestRun: fakeRequestRun{&f.jobs},
		Consumers: map[string][]string{"observability.dead_letter.retried": {"dead_letter_retrier"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func platformAdmin() *fakes {
	f := newFakes()
	f.user.PlatformAdmin = true
	return f
}

var adminRoutes = []struct {
	method, path, body string
	status             int
}{
	{"GET", "/api/v1/admin/settings", "", 200},
	{"PUT", "/api/v1/admin/settings/google.client_id", `{"value":"id"}`, 204},
	{"DELETE", "/api/v1/admin/settings/google.client_id", "", 204},
	{"GET", "/api/v1/admin/strategies", "", 200},
	{"GET", "/api/v1/admin/strategies/short_strangle", "", 200},
	{"PUT", "/api/v1/admin/strategies/short_strangle/config", `{"enabled":false,"parameters":{"sold_delta":0.25}}`, 200},
	{"DELETE", "/api/v1/admin/strategies/short_strangle/config", "", 204},
	{"POST", "/api/v1/admin/strategies", customBody, 201},
	{"PUT", "/api/v1/admin/strategies/custom_abcdefgh", customBody, 200},
	{"DELETE", "/api/v1/admin/strategies/custom_abcdefgh", "", 204},
	{"GET", "/api/v1/admin/event-types", "", 200},
	{"GET", "/api/v1/admin/events", "", 200},
	{"GET", "/api/v1/admin/events/" + adminID, "", 200},
	{"GET", "/api/v1/admin/outbox", "", 200},
	{"GET", "/api/v1/admin/dead-letters?status=open", "", 200},
	{"POST", "/api/v1/admin/dead-letters/" + adminID + "/retry", "", 204},
	{"POST", "/api/v1/admin/dead-letters/" + adminID + "/archive", "", 204},
}

func TestAdminResponsesMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, route := range adminRoutes {
		for name, tt := range map[string]struct {
			user   *fakes
			login  bool
			err    error
			status int
		}{
			"admin":     {platformAdmin(), true, nil, route.status},
			"anonymous": {platformAdmin(), false, nil, 401},
			"owner":     {newFakes(), true, nil, 403},
			"failure":   {platformAdmin(), true, errors.New("secret cause"), 500},
		} {
			if name == "failure" && strings.HasSuffix(route.path, "event-types") {
				continue // the catalog is part of the program
			}
			t.Run(route.method+" "+route.path+" "+name, func(t *testing.T) {
				r := jsonRequest(route.method, route.path, route.body)
				if tt.login {
					withSession(r)
				}
				w := httptest.NewRecorder()
				f := &adminFakes{err: tt.err}
				adminRouter(t, tt.user, f).ServeHTTP(w, r)
				if w.Code != tt.status || strings.Contains(w.Body.String(), "secret cause") {
					t.Fatalf("got %d %s, want %d", w.Code, w.Body, tt.status)
				}
				if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
					for _, p := range problems {
						t.Errorf("%s: %s %s", p.Message, p.Reason, w.Body)
					}
				}
			})
		}
	}
}

func TestAdminErrorsAndLimits(t *testing.T) {
	for name, tt := range map[string]struct {
		method, path, body string
		err                error
		status             int
		code               string
	}{
		"unknown setting":  {"PUT", "/api/v1/admin/settings/a.b", `{"value":"x"}`, settings.ErrUnknownKey, 404, "NOT_FOUND"},
		"invalid setting":  {"PUT", "/api/v1/admin/settings/a.b", `{"value":"x"}`, settings.ErrInvalidValue, 400, "VALIDATION_FAILED"},
		"empty setting":    {"PUT", "/api/v1/admin/settings/a.b", `{"value":""}`, nil, 400, "VALIDATION_FAILED"},
		"unknown strategy": {"GET", "/api/v1/admin/strategies/nothing", "", strategy.ErrUnknownStrategy, 404, "NOT_FOUND"},
		"no enabled":       {"PUT", "/api/v1/admin/strategies/box/config", `{"parameters":{}}`, nil, 400, "VALIDATION_FAILED"},
		"bad parameter": {"PUT", "/api/v1/admin/strategies/box/config", `{"enabled":true,"parameters":{"x":1}}`,
			&strategy.InvalidConfigError{Structure: strategy.Box, Parameter: "x"}, 400, "VALIDATION_FAILED"},
		"unknown event":    {"GET", "/api/v1/admin/events/" + adminID, "", observability.ErrEventNotFound, 404, "NOT_FOUND"},
		"bad event ID":     {"GET", "/api/v1/admin/events/x", "", nil, 400, "INVALID_PARAMETER"},
		"bad cursor":       {"GET", "/api/v1/admin/events?cursor=x", "", observability.ErrInvalidCursor, 400, "INVALID_PARAMETER"},
		"bad tenant":       {"GET", "/api/v1/admin/events?tenant_id=x", "", nil, 400, "INVALID_PARAMETER"},
		"limit too high":   {"GET", "/api/v1/admin/events?limit=101", "", nil, 400, "INVALID_PARAMETER"},
		"limit too low":    {"GET", "/api/v1/admin/dead-letters?limit=0", "", nil, 400, "INVALID_PARAMETER"},
		"bad status":       {"GET", "/api/v1/admin/dead-letters?status=x", "", nil, 400, "INVALID_PARAMETER"},
		"unknown letter":   {"POST", "/api/v1/admin/dead-letters/" + adminID + "/retry", "", domain.ErrDeadLetterNotFound, 404, "NOT_FOUND"},
		"already resolved": {"POST", "/api/v1/admin/dead-letters/" + adminID + "/archive", "", domain.ErrAlreadyResolved, 409, "ALREADY_RESOLVED"},
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			adminRouter(t, platformAdmin(), &adminFakes{err: tt.err}).ServeHTTP(w, withSession(jsonRequest(tt.method, tt.path, tt.body)))
			if w.Code != tt.status || !strings.Contains(w.Body.String(), `"code":"`+tt.code+`"`) {
				t.Errorf("got %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
		})
	}
}

func TestAdminInputs(t *testing.T) {
	user, f := platformAdmin(), &adminFakes{tenant: uuid.New()}
	router := adminRouter(t, user, f)
	for _, r := range []*http.Request{
		jsonRequest("PUT", "/api/v1/admin/settings/google.client_id", `{"value":"id"}`),
		jsonRequest("POST", "/api/v1/admin/dead-letters/"+adminID+"/retry", ""),
		jsonRequest("GET", "/api/v1/admin/events?type=a.b.c&limit=7&cursor=c&tenant_id="+adminID, ""),
		jsonRequest("GET", "/api/v1/admin/dead-letters", ""),
	} {
		router.ServeHTTP(httptest.NewRecorder(), withSession(r))
	}
	actor := "urn:b3lab:user:" + user.user.UserID.String()
	if f.changed.Key != "google.client_id" || f.changed.Value != "id" || f.changed.Origin.ActorURI != actor {
		t.Errorf("changed = %+v", f.changed)
	}
	if f.retried.TenantID != f.tenant || f.retried.DeadLetterID.String() != adminID || f.retried.Origin.ActorURI != actor {
		t.Errorf("retried = %+v", f.retried)
	}
	want := observability.EventFilter{Type: "a.b.c", TenantID: uuid.NullUUID{UUID: uuid.MustParse(adminID), Valid: true}, Cursor: "c", Limit: 7}
	if f.events != want || f.deadLetter.Limit != 50 {
		t.Errorf("filters = %+v, %+v", f.events, f.deadLetter)
	}
}
