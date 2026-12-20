package httpapi_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	validator "github.com/pb33f/libopenapi-validator"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/domain/identity"
	httpapi "github.com/adirkuhn/b3core/infrastructure/http"
)

type (
	fakeGoogleLogIn struct{ *fakes }
	fakeGoogleLink  struct{ *fakes }
)

// AuthURL implements the Google client. It shows its arguments in the address.
func (f *fakes) AuthURL(_ context.Context, state, nonce, verifier string) (string, error) {
	q := url.Values{"state": {state}, "nonce": {nonce}, "verifier": {verifier}}
	return "https://google.example/auth?" + q.Encode(), f.err
}

func (f *fakes) Subject(_ context.Context, code, nonce, verifier string) (string, error) {
	f.exchanged = []string{code, nonce, verifier}
	return "google-user", f.err
}

func (f fakeGoogleLogIn) Execute(_ context.Context, in app.GoogleInput) (app.LogInOutput, error) {
	f.googleLogIn = in
	return app.LogInOutput{Token: sessionToken, ExpiresAt: time.Now().Add(time.Hour)}, f.useCaseErr
}

func (f fakeGoogleLink) Execute(_ context.Context, in app.LinkGoogleInput) error {
	f.googleLink = in
	return f.useCaseErr
}

func cookieNamed(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// startGoogle returns the flow cookie and the parameters sent to Google.
func startGoogle(t *testing.T, f *fakes, purpose string) (*http.Cookie, url.Values) {
	t.Helper()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1/google/start?purpose="+purpose, "")))
	target, err := url.Parse(w.Header().Get("Location"))
	cookie := cookieNamed(w, "__Host-google")
	if err != nil || w.Code != 302 || target.Host != "google.example" || cookie == nil {
		t.Fatalf("start: %d %s %v", w.Code, w.Header(), err)
	}
	return cookie, target.Query()
}

func TestStartGoogle(t *testing.T) {
	cookie, sent := startGoogle(t, newFakes(), "login")
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge <= 0 || cookie.MaxAge > 600 {
		t.Errorf("cookie = %+v", cookie)
	}
	_, again := startGoogle(t, newFakes(), "login")
	for _, key := range []string{"state", "nonce", "verifier"} {
		if len(sent.Get(key)) < 26 || sent.Get(key) == again.Get(key) {
			t.Errorf("%s is not random: %q, %q", key, sent.Get(key), again.Get(key))
		}
	}
}

func TestFinishGoogle(t *testing.T) {
	for name, tt := range map[string]struct {
		purpose    string
		change     func(r *http.Request, q url.Values)
		clientErr  error
		useCaseErr error
		anonymous  bool
		want       string
	}{
		"log in":         {purpose: "login", want: "/"},
		"link":           {purpose: "link", want: "/account?google=linked"},
		"other state":    {purpose: "login", change: func(_ *http.Request, q url.Values) { q.Set("state", "x") }, want: "/login?error=GOOGLE_REFUSED"},
		"no state":       {purpose: "login", change: func(_ *http.Request, q url.Values) { q.Del("state") }, want: "/login?error=GOOGLE_REFUSED"},
		"no cookie":      {purpose: "login", change: func(r *http.Request, _ url.Values) { r.Header.Del("Cookie") }, want: "/login?error=GOOGLE_REFUSED"},
		"user declined":  {purpose: "login", change: func(_ *http.Request, q url.Values) { q.Del("code"); q.Set("error", "access_denied") }, want: "/login?error=GOOGLE_REFUSED"},
		"bad token":      {purpose: "login", clientErr: identity.ErrGoogleRefused, want: "/login?error=GOOGLE_REFUSED"},
		"not linked":     {purpose: "login", useCaseErr: identity.ErrGoogleNotLinked, want: "/login?error=GOOGLE_NOT_LINKED"},
		"taken":          {purpose: "link", useCaseErr: identity.ErrGoogleTaken, want: "/account?error=GOOGLE_TAKEN"},
		"link anonymous": {purpose: "link", anonymous: true, want: "/account?error=NOT_AUTHENTICATED"},
		"failure":        {purpose: "login", useCaseErr: errors.New("secret"), want: "/login?error=INTERNAL_ERROR"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakes()
			flow, sent := startGoogle(t, f, tt.purpose)
			f.err, f.useCaseErr = tt.clientErr, tt.useCaseErr
			q := url.Values{"code": {"the-code"}, "state": {sent.Get("state")}}
			r := jsonRequest("GET", "/api/v1/google/callback", "")
			r.AddCookie(flow)
			if !tt.anonymous {
				withSession(r)
			}
			if tt.change != nil {
				tt.change(r, q)
			}
			r.URL.RawQuery = q.Encode()
			w := httptest.NewRecorder()
			f.api(t).ServeHTTP(w, r)
			if w.Code != 302 || w.Header().Get("Location") != tt.want {
				t.Fatalf("got %d %q, want %q", w.Code, w.Header().Get("Location"), tt.want)
			}
			if c := cookieNamed(w, "__Host-google"); c == nil || c.MaxAge >= 0 {
				t.Errorf("the flow cookie stays usable: %+v", c)
			}
			session := cookieNamed(w, "__Host-session")
			if (session != nil) != (tt.want == "/") {
				t.Errorf("session cookie = %+v", session)
			}
			switch name {
			case "log in":
				if f.googleLogIn.Subject != "google-user" || strings.Join(f.exchanged, " ") != "the-code "+sent.Get("nonce")+" "+sent.Get("verifier") {
					t.Errorf("input = %+v, exchanged = %v", f.googleLogIn, f.exchanged)
				}
			case "link":
				if f.googleLink.Identity != f.user || f.googleLink.Subject != "google-user" {
					t.Errorf("input = %+v", f.googleLink)
				}
			case "other state", "no state", "no cookie", "user declined", "link anonymous":
				if f.exchanged != nil {
					t.Error("the code was exchanged")
				}
			}
		})
	}
}

func TestGoogleResponsesMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	unconfigured := newFakes()
	unconfigured.err = identity.ErrGoogleNotConfigured
	crossSite := withSession(jsonRequest("GET", "/api/v1/google/start?purpose=link", ""))
	crossSite.Header.Set("Sec-Fetch-Site", "cross-site")
	for name, tt := range map[string]struct {
		f       *fakes
		request *http.Request
		status  int
	}{
		"start":          {newFakes(), jsonRequest("GET", "/api/v1/google/start", ""), 302},
		"bad purpose":    {newFakes(), jsonRequest("GET", "/api/v1/google/start?purpose=x", ""), 400},
		"link anonymous": {newFakes(), jsonRequest("GET", "/api/v1/google/start?purpose=link", ""), 401},
		"link by others": {newFakes(), crossSite, 403},
		"not configured": {unconfigured, jsonRequest("GET", "/api/v1/google/start", ""), 409},
		"callback":       {newFakes(), jsonRequest("GET", "/api/v1/google/callback", ""), 302},
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tt.f.api(t).ServeHTTP(w, tt.request)
			if w.Code != tt.status {
				t.Fatalf("got %d %s, want %d", w.Code, w.Body, tt.status)
			}
			if ok, problems := v.ValidateHttpResponse(tt.request, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s", p.Message, p.Reason)
				}
			}
		})
	}
}

func TestRefusedGoogleLoginIsLogged(t *testing.T) {
	f := newFakes()
	flow, sent := startGoogle(t, f, "login")
	f.err = fmt.Errorf("%w: invalid_client", identity.ErrGoogleRefused)
	var logged bytes.Buffer
	b := base()
	b.Log = slog.New(slog.NewJSONHandler(&logged, nil))
	router, err := httpapi.NewAPIRouter(httpapi.API{Base: b, Google: f})
	if err != nil {
		t.Fatal(err)
	}
	r := jsonRequest("GET", "/api/v1/google/callback?code=the-code&state="+sent.Get("state"), "")
	r.AddCookie(flow)
	router.ServeHTTP(httptest.NewRecorder(), r)
	if got := logged.String(); !strings.Contains(got, "invalid_client") || strings.Contains(got, "the-code") {
		t.Errorf("log = %s", got)
	}
}
