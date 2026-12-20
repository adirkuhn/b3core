package identity_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/application/tenancy"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
)

const password = "correct horse battery"

var (
	now         = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	correlation = uuid.New()
	errFailed   = errors.New("storage failed")
)

// world is an in-memory implementation of all ports.
type world struct {
	login    *identity.Login
	identity *identity.Identity
	admin    bool
	blocked  bool
	failWith error

	verified []string
	resets   int
	scopes   []uuid.UUID
	sessions map[[32]byte]identity.Session
	touched  int
	linked   []string
	linkErr  error
	users    []identity.User
	tenants  []tenancy.CreateTenantInput
	events   []events.Event
}

func (w *world) LoginByEmail(_ context.Context, email string) (identity.Login, bool, error) {
	if w.login == nil || email != "ana@example.com" {
		return identity.Login{}, false, nil
	}
	return *w.login, true, nil
}

func (w *world) IdentityBySession(context.Context, [32]byte) (identity.Identity, bool, error) {
	if w.identity == nil {
		return identity.Identity{}, false, nil
	}
	return *w.identity, true, nil
}

func (w *world) Hash(_ context.Context, p string) (string, error) { return "hash:" + p, nil }
func (w *world) Verify(_ context.Context, p, hash string) (bool, error) {
	w.verified = append(w.verified, hash)
	return hash == "hash:"+p, nil
}
func (w *world) Take(string, string) bool  { return !w.blocked }
func (w *world) Reset(string, string)      { w.resets++ }
func (w *world) Matches(token string) bool { return token == "setup-token" }
func (w *world) Now() time.Time            { return now }
func (w *world) WithTenant(ctx context.Context, id uuid.UUID, fn func(context.Context) error) error {
	w.scopes = append(w.scopes, id)
	return fn(ctx)
}
func (w *world) Record(_ context.Context, e events.Event) error {
	w.events = append(w.events, e)
	return w.failWith
}
func (w *world) Execute(_ context.Context, in tenancy.CreateTenantInput) (tenancy.CreateTenantOutput, error) {
	w.tenants = append(w.tenants, in)
	return tenancy.CreateTenantOutput{ID: in.ID}, nil
}
func (w *world) LockPlatformAdmins(context.Context) (bool, error) { return w.admin, nil }

type userStore struct{ *world }

func (s userStore) Create(_ context.Context, u identity.User) error {
	s.users = append(s.users, u)
	return nil
}

type sessionStore struct{ *world }

func (s sessionStore) Create(_ context.Context, session identity.Session) error {
	if s.sessions == nil {
		s.world.sessions = map[[32]byte]identity.Session{}
	}
	s.sessions[session.TokenHash] = session
	return nil
}
func (s sessionStore) Touch(context.Context, [32]byte, time.Time) error { s.touched++; return nil }
func (s sessionStore) Delete(_ context.Context, hash [32]byte) (bool, error) {
	_, ok := s.sessions[hash]
	delete(s.sessions, hash)
	return ok, nil
}

func (w *world) logIn(t *testing.T, email, password string) (app.LogInOutput, error) {
	t.Helper()
	return app.NewLogIn(w, w, w, w, sessionStore{w}, w, w).Execute(t.Context(), app.LogInInput{
		Email: email, Password: password, Address: "192.0.2.1", CorrelationID: correlation,
	})
}

func (w *world) eventTypes() []string {
	var types []string
	for _, e := range w.events {
		types = append(types, e.Type)
	}
	return types
}

func newWorld() *world {
	return &world{login: &identity.Login{UserID: uuid.New(), TenantID: uuid.New(), PasswordHash: "hash:" + password}}
}

func TestLogIn(t *testing.T) {
	w := newWorld()
	out, err := w.logIn(t, " Ana@Example.com", password)
	if err != nil {
		t.Fatal(err)
	}
	want := identity.Session{TokenHash: identity.HashSessionToken(out.Token), TenantID: w.login.TenantID,
		UserID: w.login.UserID, CreatedAt: now, ExpiresAt: now.Add(identity.SessionLifetime)}
	if got := w.sessions[want.TokenHash]; got != want || out.Token == "" || !out.ExpiresAt.Equal(want.ExpiresAt) {
		t.Errorf("session = %+v, want %+v", got, want)
	}
	if !slices.Equal(w.eventTypes(), []string{"identity.session.started"}) ||
		w.events[0].Origin.ActorURI != identity.URI(w.login.UserID) || w.events[0].Origin.CorrelationID != correlation {
		t.Errorf("events = %+v", w.events)
	}
	if !slices.Equal(w.scopes, []uuid.UUID{w.login.TenantID}) || w.resets != 1 {
		t.Errorf("scopes = %v, resets = %d", w.scopes, w.resets)
	}
}

func TestLogInFailuresLookTheSame(t *testing.T) {
	for name, tt := range map[string][2]string{
		"wrong password": {"ana@example.com", "wrong"},
		"unknown email":  {"bob@example.com", password},
		"invalid email":  {"not an address", password},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			out, err := w.logIn(t, tt[0], tt[1])
			if !errors.Is(err, identity.ErrInvalidCredentials) || out != (app.LogInOutput{}) {
				t.Errorf("got %+v, %v", out, err)
			}
			if len(w.verified) != 1 {
				t.Errorf("verified %d hashes, want 1 so that the time reveals nothing", len(w.verified))
			}
			if len(w.sessions) != 0 || w.resets != 0 {
				t.Error("a failed login changed the state")
			}
		})
	}
}

func TestLogInIsLimitedBeforeHashing(t *testing.T) {
	w := newWorld()
	w.blocked = true
	if _, err := w.logIn(t, "ana@example.com", password); !errors.Is(err, identity.ErrTooManyAttempts) || len(w.verified) != 0 {
		t.Errorf("error = %v, verified = %d", err, len(w.verified))
	}
}

func TestLogInReportsStorageErrors(t *testing.T) {
	w := newWorld()
	w.failWith = errFailed
	if out, err := w.logIn(t, "ana@example.com", password); !errors.Is(err, errFailed) || out.Token != "" {
		t.Errorf("got %+v, %v", out, err)
	}
}

func TestLogOut(t *testing.T) {
	w := newWorld()
	in, err := w.logIn(t, "ana@example.com", password)
	if err != nil {
		t.Fatal(err)
	}
	logOut := app.NewLogOut(w, sessionStore{w}, w, w)
	for range 2 {
		err := logOut.Execute(t.Context(), app.LogOutInput{Token: in.Token, CorrelationID: correlation,
			Identity: identity.Identity{UserID: w.login.UserID, TenantID: w.login.TenantID}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(w.sessions) != 0 || !slices.Equal(w.eventTypes(), []string{"identity.session.started", "identity.session.ended"}) {
		t.Errorf("sessions = %d, events = %v", len(w.sessions), w.eventTypes())
	}
}

func TestAuthenticate(t *testing.T) {
	for name, tt := range map[string]struct {
		idle    time.Duration
		touches int
	}{"recent": {time.Minute, 0}, "idle": {6 * time.Minute, 1}} {
		t.Run(name, func(t *testing.T) {
			want := identity.Identity{UserID: uuid.New(), TenantID: uuid.New(), LastSeenAt: now.Add(-tt.idle)}
			w := &world{identity: &want}
			got, err := app.NewAuthenticate(w, w, sessionStore{w}, w).Execute(t.Context(), "token")
			if got != want || err != nil || w.touched != tt.touches {
				t.Errorf("got %+v, %v, touched = %d", got, err, w.touched)
			}
		})
	}
	w := &world{}
	if _, err := app.NewAuthenticate(w, w, sessionStore{w}, w).Execute(t.Context(), "token"); !errors.Is(err, identity.ErrNotAuthenticated) {
		t.Errorf("error = %v, want ErrNotAuthenticated", err)
	}
}

func TestSetUp(t *testing.T) {
	valid := app.SetUpInput{Token: "setup-token", TenantName: "Acme", Email: "Ana@example.com", Password: password, CorrelationID: correlation}
	for name, tt := range map[string]struct {
		change func(*app.SetUpInput, *world)
		want   error
	}{
		"valid":         {func(*app.SetUpInput, *world) {}, nil},
		"wrong token":   {func(in *app.SetUpInput, _ *world) { in.Token = "x" }, identity.ErrSetupRefused},
		"already done":  {func(_ *app.SetUpInput, w *world) { w.admin = true }, identity.ErrSetupRefused},
		"bad email":     {func(in *app.SetUpInput, _ *world) { in.Email = "x" }, identity.ErrInvalidEmail},
		"weak password": {func(in *app.SetUpInput, _ *world) { in.Password = "x" }, identity.ErrInvalidPassword},
	} {
		t.Run(name, func(t *testing.T) {
			w, in := &world{}, valid
			tt.change(&in, w)
			out, err := app.NewSetUp(w, w, w, w, userStore{w}, w, w).Execute(t.Context(), in)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			if tt.want != nil {
				if len(w.users)+len(w.tenants) != 0 {
					t.Error("a refused setup created something")
				}
				return
			}
			want := identity.User{ID: out.UserID, TenantID: out.TenantID, Email: "ana@example.com",
				PasswordHash: "hash:" + password, Role: identity.RoleOwner, PlatformAdmin: true, CreatedAt: now}
			if len(w.users) != 1 || w.users[0] != want || out.UserID == uuid.Nil || out.TenantID == uuid.Nil {
				t.Errorf("users = %+v, want %+v", w.users, want)
			}
			if len(w.tenants) != 1 || w.tenants[0].ID != out.TenantID || w.tenants[0].Name != "Acme" ||
				!slices.Equal(w.scopes, []uuid.UUID{out.TenantID}) || !slices.Equal(w.eventTypes(), []string{"identity.user.created"}) {
				t.Errorf("tenants = %+v, scopes = %v, events = %v", w.tenants, w.scopes, w.eventTypes())
			}
		})
	}
}
