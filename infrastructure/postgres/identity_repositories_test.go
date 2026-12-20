package postgres_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/application/tenancy"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/infrastructure/crypto"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
	"github.com/adirkuhn/b3core/infrastructure/ratelimit"
	"github.com/adirkuhn/b3core/internal/eventrecord"
)

type anyToken struct{}

func (anyToken) Matches(string) bool { return true }

// TestAccountLifecycle runs setup, login, requests and logout on PostgreSQL.
func TestAccountLifecycle(t *testing.T) {
	ctx := t.Context()
	adminDB, err := postgres.Open(pgtest.RoleDSN(t, pgtest.AdminRole))
	if err != nil {
		t.Fatal(err)
	}
	appDB := openApp(t)
	clock, recorder, hasher := systemClock{}, eventrecord.Recorder{}, crypto.NewPasswordHasher(2)
	adminTx, appTx := postgres.NewTransactor(adminDB), postgres.NewTransactor(appDB)
	setUp := app.NewSetUp(anyToken{}, hasher, adminTx,
		tenancy.NewCreateTenant(adminTx, postgres.TenantRepository{}, recorder, clock), postgres.UserRepository{}, recorder, clock)

	// Two setups at once: the lock must let only one succeed.
	const password = "correct horse battery"
	var done, refused atomic.Int32
	var wg sync.WaitGroup
	for _, email := range []string{"first@example.com", "second@example.com"} {
		wg.Go(func() {
			_, err := setUp.Execute(ctx, app.SetUpInput{TenantName: "Acme", Email: email, Password: password, CorrelationID: uuid.New()})
			switch {
			case err == nil:
				done.Add(1)
			case errors.Is(err, identity.ErrSetupRefused):
				refused.Add(1)
			default:
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if done.Load() != 1 || refused.Load() != 1 {
		t.Fatalf("setups done = %d, refused = %d, want 1 and 1", done.Load(), refused.Load())
	}
	var email string
	if err := pgtest.ConnectAsAdmin(t).QueryRow(ctx, "SELECT email FROM users WHERE platform_admin").Scan(&email); err != nil {
		t.Fatal(err)
	}

	directory := postgres.NewDirectory(appDB)
	logIn := app.NewLogIn(directory, hasher, ratelimit.NewLogins(time.Now), appTx, postgres.SessionRepository{}, recorder, clock)
	if _, err := logIn.Execute(ctx, app.LogInInput{Email: email, Password: "wrong", CorrelationID: uuid.New()}); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Errorf("wrong password: %v", err)
	}
	session, err := logIn.Execute(ctx, app.LogInInput{Email: email, Password: password, CorrelationID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := pgtest.ConnectAsAdmin(t).Exec(ctx, "UPDATE sessions SET last_seen_at = now() - interval '1 hour'"); err != nil {
		t.Fatal(err)
	}
	authenticate := app.NewAuthenticate(directory, appTx, postgres.SessionRepository{}, clock)
	user, err := authenticate.Execute(ctx, session.Token)
	if err != nil || user.Email != email || !user.PlatformAdmin || user.Role != identity.RoleOwner {
		t.Fatalf("Authenticate() = %+v, %v", user, err)
	}
	if again, err := authenticate.Execute(ctx, session.Token); err != nil || time.Since(again.LastSeenAt) > time.Minute {
		t.Errorf("the session was not extended: %+v, %v", again, err)
	}

	logOut := app.NewLogOut(appTx, postgres.SessionRepository{}, recorder, clock)
	if err := logOut.Execute(ctx, app.LogOutInput{Token: session.Token, Identity: user, CorrelationID: uuid.New()}); err != nil {
		t.Fatal(err)
	}
	if _, err := authenticate.Execute(ctx, session.Token); !errors.Is(err, identity.ErrNotAuthenticated) {
		t.Errorf("after logout: %v, want ErrNotAuthenticated", err)
	}
}

func TestDuplicateEmailIsReported(t *testing.T) {
	u := seedUser(t)
	tenant := uuid.MustParse(u.tenant)
	err := postgres.NewTransactor(openApp(t)).WithTenant(t.Context(), tenant, func(ctx context.Context) error {
		return postgres.UserRepository{}.Create(ctx, identity.User{ID: uuid.New(), TenantID: tenant, Email: u.email,
			PasswordHash: "h", Role: identity.RoleMember, CreatedAt: time.Now()})
	})
	if !errors.Is(err, identity.ErrEmailTaken) {
		t.Errorf("error = %v, want ErrEmailTaken", err)
	}
}

func TestLinkGoogle(t *testing.T) {
	a, b := seedUser(t), seedUser(t)
	db := openApp(t)
	link := func(u seededUser, subject string) error {
		return postgres.NewTransactor(db).WithTenant(t.Context(), uuid.MustParse(u.tenant), func(ctx context.Context) error {
			return postgres.UserRepository{}.LinkGoogle(ctx, uuid.MustParse(u.id), subject)
		})
	}
	subject := uuid.NewString()
	if err := link(a, subject); err != nil {
		t.Fatal(err)
	}
	if err := link(b, subject); !errors.Is(err, identity.ErrGoogleTaken) {
		t.Errorf("second user: %v, want ErrGoogleTaken", err)
	}
	directory := postgres.NewDirectory(db)
	if login, found, err := directory.LoginByGoogle(t.Context(), subject); !found || err != nil || login.UserID.String() != a.id {
		t.Errorf("LoginByGoogle() = %+v, %v, %v", login, found, err)
	}
	if _, found, err := directory.LoginByGoogle(t.Context(), "nobody"); found || err != nil {
		t.Errorf("unknown account: %v, %v", found, err)
	}
}
