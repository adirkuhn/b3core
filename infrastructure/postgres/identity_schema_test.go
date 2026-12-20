package postgres_test

import (
	"context"
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

const systemTenant = "00000000-0000-0000-0000-000000000001"

type seededUser struct {
	seeded
	id, email string
	tokenHash []byte
}

// seedUser adds a user with a valid session to a new tenant.
func seedUser(t *testing.T) seededUser {
	t.Helper()
	u := seededUser{seeded: seed(t)}
	admin := pgtest.ConnectAsAdmin(t)
	if err := admin.QueryRow(t.Context(), "SELECT gen_random_uuid()::text").Scan(&u.id); err != nil {
		t.Fatal(err)
	}
	u.email = u.id + "@example.com"
	hash := sha256.Sum256([]byte(u.id))
	u.tokenHash = hash[:]
	exec(t, admin, `INSERT INTO users (id, tenant_id, email, password_hash, google_subject, role)
		VALUES ($1::text::uuid, $2, $3, 'hash', $1::text, 'owner')`, u.id, u.tenant, u.email)
	exec(t, admin, `INSERT INTO sessions (token_hash, tenant_id, user_id, expires_at)
		VALUES ($1, $2, $3, now() + interval '1 day')`, u.tokenHash, u.tenant, u.id)
	return u
}

func TestIdentityTablesAreIsolated(t *testing.T) {
	a, b := seedUser(t), seedUser(t)
	app := connectAs(t, pgtest.AppRole)
	for _, table := range []string{"users", "sessions"} {
		asTenant(t, app, a.tenant, func(tx pgx.Tx) {
			if n := count(t, tx, "SELECT count(*) FROM "+table); n != 1 {
				t.Errorf("%s: visible rows = %d, want 1", table, n)
			}
			if n := count(t, tx, "SELECT count(*) FROM "+table+" WHERE tenant_id = $1", b.tenant); n != 0 {
				t.Errorf("%s: rows of the other tenant = %d", table, n)
			}
		})
	}
	asTenant(t, app, a.tenant, func(tx pgx.Tx) {
		if n := exec(t, tx, "DELETE FROM sessions WHERE user_id = $1", b.id); n != 0 {
			t.Error("deleted a session of the other tenant")
		}
	})
}

func TestAppCannotCreatePlatformAdmins(t *testing.T) {
	u := seedUser(t)
	app := connectAs(t, pgtest.AppRole)
	for _, query := range []string{
		"UPDATE users SET platform_admin = true",
		"INSERT INTO users (id, tenant_id, email, password_hash, role, platform_admin) SELECT gen_random_uuid(), tenant_id, 'x@example.com', 'h', 'member', true FROM users",
		"UPDATE users SET role = 'owner'",
	} {
		asTenant(t, app, u.tenant, func(tx pgx.Tx) {
			_, err := tx.Exec(t.Context(), query)
			assertCode(t, err, insufficientPrivilege)
		})
	}
}

func TestLoginLookupsWorkWithoutTenant(t *testing.T) {
	u := seedUser(t)
	app := connectAs(t, pgtest.AppRole)
	for query, arg := range map[string]any{
		"SELECT count(*) FROM find_login_by_email($1) WHERE tenant_id = $2::uuid AND user_id = $3::uuid":  u.email,
		"SELECT count(*) FROM find_login_by_google($1) WHERE tenant_id = $2::uuid AND user_id = $3::uuid": u.id,
		"SELECT count(*) FROM find_session($1) WHERE tenant_id = $2::uuid AND user_id = $3::uuid":         u.tokenHash,
	} {
		if n := count(t, app, query, arg, u.tenant, u.id); n != 1 {
			t.Errorf("%s: found %d, want 1", query, n)
		}
	}
	relay := connectAs(t, pgtest.RelayRole)
	_, err := relay.Exec(t.Context(), "SELECT * FROM find_login_by_email('x')")
	assertCode(t, err, insufficientPrivilege)
}

func TestOldSessionsAreNotFound(t *testing.T) {
	for name, change := range map[string]string{
		"expired": "expires_at = now() - interval '1 second'",
		"idle":    "last_seen_at = now() - interval '12 hours 1 second'",
	} {
		t.Run(name, func(t *testing.T) {
			u := seedUser(t)
			exec(t, pgtest.ConnectAsAdmin(t), "UPDATE sessions SET "+change+" WHERE token_hash = $1", u.tokenHash)
			if n := count(t, connectAs(t, pgtest.AppRole), "SELECT count(*) FROM find_session($1)", u.tokenHash); n != 0 {
				t.Error("the session is still valid")
			}
		})
	}
}

func TestEmailsAreUniqueAndLowerCase(t *testing.T) {
	u := seedUser(t)
	admin := pgtest.ConnectAsAdmin(t)
	const insert = `INSERT INTO users (id, tenant_id, email, password_hash, role) VALUES (gen_random_uuid(), $1, $2, 'h', 'member')`
	_, err := admin.Exec(t.Context(), insert, u.tenant, u.email)
	assertCode(t, err, uniqueViolation)
	_, err = admin.Exec(t.Context(), insert, u.tenant, strings.ToUpper(u.email))
	assertCode(t, err, "23514") // check_violation
}

func TestConfigurationIsWrittenOnlyByAdmin(t *testing.T) {
	const insert = "INSERT INTO system_configs (key, tenant_id, secret) VALUES ($1, $2, '\\x00')"
	asTenant(t, connectAs(t, pgtest.AppRole), systemTenant, func(tx pgx.Tx) {
		_, err := tx.Exec(t.Context(), insert, "google.client_secret", systemTenant)
		assertCode(t, err, insufficientPrivilege)
	})
	admin := connectAs(t, pgtest.AdminRole)
	asTenant(t, admin, systemTenant, func(tx pgx.Tx) {
		exec(t, tx, insert, "google.client_secret", systemTenant)
	})
	s := seed(t)
	asTenant(t, admin, s.tenant, func(tx pgx.Tx) {
		_, err := tx.Exec(t.Context(), insert, "google.client_id", s.tenant)
		assertCode(t, err, "23514")
	})
}

func TestAdminReadsAllTenantsButWritesOne(t *testing.T) {
	a, b := seedUser(t), seedUser(t)
	tx, err := connectAs(t, pgtest.AdminRole).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	for _, table := range []string{"domain_events", "outbox", "processed_events", "dead_letters", "users"} {
		if n := count(t, tx, "SELECT count(*) FROM "+table+" WHERE tenant_id IN ($1, $2)", a.tenant, b.tenant); n != 2 {
			t.Errorf("%s: rows of both tenants = %d, want 2", table, n)
		}
	}
	if n := count(t, tx, "SELECT count(*) FROM sessions"); n != 0 {
		t.Errorf("admin sees %d sessions, want 0", n)
	}
	exec(t, tx, "SELECT set_config('app.current_tenant', $1, true)", a.tenant)
	const archive = "UPDATE dead_letters SET status = 'archived', resolved_at = now() WHERE event_id = $1"
	if n := exec(t, tx, archive, b.event); n != 0 {
		t.Error("changed a dead letter of another tenant")
	}
	if n := exec(t, tx, archive, a.event); n != 1 {
		t.Error("could not change a dead letter of the selected tenant")
	}
}
