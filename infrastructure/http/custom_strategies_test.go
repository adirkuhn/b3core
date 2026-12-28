package httpapi_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pb33f/libopenapi-validator"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/strategy"
)

const customBody = `{"name":"Trava de alta","description":"Compra ATM, vende 10% acima","enabled":true,"template":{
	"legs":[{"side":"buy","instrument":"call","ratio":1,"strike":"atm"},
		{"side":"sell","instrument":"call","ratio":1,"strike":"from_leg","from":0,"value":0.1,"later":true}],
	"regimes":["uptrend"],"iv_brackets":["low","middle"],"direction":"bullish",
	"expiry":{"nearest":10,"typical":21,"farthest":45},"later_expiry":{"nearest":10,"typical":21,"farthest":90},
	"take_profit":0.5,"stop_loss":0.5,"exit_sessions":3}}`

type (
	fakeCreateCustom struct{ *adminFakes }
	fakeChangeCustom struct{ *adminFakes }
	fakeDeleteCustom struct{ *adminFakes }
	fakePreview      struct{ *fakes }
)

func builtOf(in appstrategy.CustomStrategyInput) strategy.CustomStrategy {
	at := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	return strategy.CustomStrategy{ID: uuid.New(), Key: "custom_abcdefgh", Name: in.Name, Description: in.Description, Enabled: in.Enabled,
		Template: in.Template, CreatedAt: at, UpdatedAt: at}
}

func (f fakeCreateCustom) Execute(_ context.Context, in appstrategy.CustomStrategyInput) (strategy.CustomStrategy, error) {
	f.built = in
	return builtOf(in), f.err
}

func (f fakeChangeCustom) Execute(_ context.Context, key strategy.Structure, in appstrategy.CustomStrategyInput) (strategy.CustomStrategy, error) {
	f.built, f.builtKey = in, key
	return builtOf(in), f.err
}

func (f fakeDeleteCustom) Execute(_ context.Context, key strategy.Structure, _ events.Origin) error {
	f.deleted = key
	return f.err
}

func (f fakePreview) Execute(_ context.Context, in appstrategy.PreviewInput) (appstrategy.Preview, error) {
	f.previewed = in
	session := calendar.Date(2026, 12, 18)
	idea := strategy.Idea{Structure: "custom_aaaaaaaa", Expiry: calendar.Date(2027, 1, 15), Legs: strategy.Position{
		{Side: strategy.Buy, Instrument: strategy.Call, Ticker: "ABCDA40", Strike: 40, Price: 2, Quantity: 1},
		{Side: strategy.Sell, Instrument: strategy.Call, Ticker: "ABCDA44", Strike: 44, Price: 0.5, Quantity: 1},
	}, ProbTheoretical: 0.4, Plan: &strategy.Plan{ExitBy: calendar.Date(2027, 1, 12), ProfitTarget: new(1.25), StopLoss: new(0.75)}}
	return appstrategy.Preview{Key: strategy.Key{Underlying: in.Ticker, Structure: idea.Structure, Regime: chart.Uptrend, Bracket: strategy.Low,
		Season: strategy.Ordinary}, Date: session, Ideas: []strategy.Idea{idea}, Reasons: []strategy.Reason{strategy.NoStrikes}, Called: true}, f.useCaseErr
}

func TestAnAdminBuildsAStrategy(t *testing.T) {
	f := &adminFakes{}
	w := httptest.NewRecorder()
	adminRouter(t, platformAdmin(), f).ServeHTTP(w, withSession(jsonRequest("POST", "/api/v1/admin/strategies", customBody)))
	if w.Code != 201 || f.built.Name != "Trava de alta" || len(f.built.Template.Legs) != 2 || f.built.Template.Legs[1].From != 0 ||
		f.built.Template.Legs[1].Value != 0.1 || !f.built.Template.Legs[1].Later || f.built.Template.LaterExpiry.Farthest != 90 ||
		f.built.Template.Direction != chart.Bullish || f.built.Origin.ActorURI == "" {
		t.Fatalf("got %d %s, input %+v", w.Code, w.Body, f.built)
	}
	if !strings.Contains(w.Body.String(), `"family":"custom"`) || !strings.Contains(w.Body.String(), `"uri":"urn:b3lab:strategy:custom:`) {
		t.Errorf("body = %s", w.Body)
	}
	for name, tt := range map[string]struct {
		body   string
		err    error
		status int
		want   string
	}{
		"a rule of the template": {customBody, &strategy.InvalidCustomError{Field: "legs.1.ratio"}, 400, `"field":"template.legs.1.ratio"`},
		"the name":               {customBody, &strategy.InvalidCustomError{Field: "name"}, 400, `"field":"name"`},
		"too many":               {customBody, strategy.ErrTooManyCustom, 409, "TOO_MANY_CUSTOM_STRATEGIES"},
		"five legs": {strings.Replace(customBody, `"legs":[`, `"legs":[{"side":"buy","instrument":"stock","ratio":1},{"side":"buy","instrument":"stock","ratio":1},{"side":"buy","instrument":"stock","ratio":1},`, 1),
			nil, 400, "VALIDATION_FAILED"},
		"a ratio of 11":    {strings.Replace(customBody, `"ratio":1,"strike":"atm"`, `"ratio":11,"strike":"atm"`, 1), nil, 400, "VALIDATION_FAILED"},
		"an unknown field": {strings.Replace(customBody, `"enabled":true`, `"enabled":true,"key":"custom_zzzzzzzz"`, 1), nil, 400, "MALFORMED_BODY"},
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			adminRouter(t, platformAdmin(), &adminFakes{err: tt.err}).ServeHTTP(w, withSession(jsonRequest("POST", "/api/v1/admin/strategies", tt.body)))
			if w.Code != tt.status || !strings.Contains(w.Body.String(), tt.want) {
				t.Errorf("got %d %s", w.Code, w.Body)
			}
		})
	}
	// A strategy of the engine is tuned, never rewritten nor deleted.
	w = httptest.NewRecorder()
	adminRouter(t, platformAdmin(), &adminFakes{err: strategy.ErrBuiltIn}).ServeHTTP(w,
		withSession(jsonRequest("DELETE", "/api/v1/admin/strategies/short_strangle", "")))
	if w.Code != 409 || !strings.Contains(w.Body.String(), "BUILT_IN_STRATEGY") {
		t.Errorf("delete a built-in: %d %s", w.Code, w.Body)
	}
}

func TestAPlatformAdminPreviewsATemplate(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	body := `{"ticker":"petr4","template":` + customBody[strings.Index(customBody, `"template":`)+len(`"template":`):len(customBody)-1] + `}`
	for name, tt := range map[string]struct {
		admin  bool
		status int
	}{
		"an admin": {true, 200},
		"a member": {false, 403},
	} {
		t.Run(name, func(t *testing.T) {
			f, w := newFakes(), httptest.NewRecorder()
			f.user.PlatformAdmin = tt.admin
			r := withSession(jsonRequest("POST", "/api/v1/strategies/preview", body))
			f.api(t).ServeHTTP(w, r)
			if w.Code != tt.status {
				t.Fatalf("got %d %s", w.Code, w.Body)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s", p.Message, p.Reason)
				}
			}
			if tt.admin && (f.previewed.Ticker != "PETR4" || len(f.previewed.Template.Legs) != 2 ||
				!strings.Contains(w.Body.String(), `"profit_target":1.25`)) {
				t.Errorf("input %+v, body %s", f.previewed, w.Body)
			}
		})
	}
	f, w := newFakes(), httptest.NewRecorder()
	r := withSession(jsonRequest("GET", "/api/v1/strategies/custom", ""))
	f.api(t).ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Errorf("names: %d %s", w.Code, w.Body)
	}
	if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
		for _, p := range problems {
			t.Errorf("%s: %s", p.Message, p.Reason)
		}
	}
}
