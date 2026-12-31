package postgres_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

// unprotectedTables lists tables without forced RLS or without a policy for
// the app role. The migration history and the listed tables are exempt. They hold
// nothing that belongs to a tenant.
const unprotectedTables = `
	SELECT c.relname::text
	FROM pg_class c
	WHERE c.relnamespace = 'public'::regnamespace
	  AND c.relkind IN ('r', 'p')
	  AND c.relname <> ALL (ARRAY['goose_db_version', 'assets', 'daily_bars', 'intraday_bars', 'provisional_bars', 'options', 'option_prices', 'b3_file_sessions', 'risk_free_rates', 'delayed_quotes', 'option_delayed_quotes', 'job_runs', 'strategy_scenarios',
	      'companies', 'company_tickers', 'company_flows', 'company_balances', 'company_capital', 'company_releases', 'cvm_archives', 'chart_signals', 'swing_readings'])
	  AND NOT (c.relrowsecurity AND c.relforcerowsecurity AND EXISTS (
	      SELECT 1 FROM pg_policy p
	      WHERE p.polrelid = c.oid AND 'b3core_app'::regrole = ANY (p.polroles)))
	ORDER BY 1`

func TestEveryTableForcesRLS(t *testing.T) {
	tx, err := pgtest.ConnectAsAdmin(t).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	// The unsafe table proves that the query detects a missing protection.
	exec(t, tx, "CREATE TABLE unsafe_example (tenant_id uuid NOT NULL)")
	rows, err := tx.Query(t.Context(), unprotectedTables)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"unsafe_example"}; !slices.Equal(got, want) {
		t.Errorf("unprotected tables = %v, want only %v", got, want)
	}
}

func TestRolesCannotBypassRLS(t *testing.T) {
	for _, role := range []string{pgtest.AppRole, pgtest.RelayRole, pgtest.AdminRole, pgtest.IngestRole} {
		n := count(t, pgtest.ConnectAsAdmin(t), `SELECT count(*) FROM pg_roles
			WHERE rolname = $1 AND NOT rolsuper AND NOT rolbypassrls AND NOT rolcreaterole AND NOT rolcreatedb`, role)
		if n != 1 {
			t.Errorf("%s is missing or has elevated attributes", role)
		}
	}
}

func TestAppReadsOnlyItsOwnTenant(t *testing.T) {
	a, b := seed(t), seed(t)
	app := connectAs(t, pgtest.AppRole)

	for table, column := range map[string]string{
		"tenants":          "id",
		"domain_events":    "tenant_id",
		"processed_events": "tenant_id",
		"dead_letters":     "tenant_id",
	} {
		t.Run(table, func(t *testing.T) {
			asTenant(t, app, a.tenant, func(tx pgx.Tx) {
				if n := count(t, tx, "SELECT count(*) FROM "+table); n != 1 {
					t.Errorf("visible rows = %d, want only the tenant's own", n)
				}
				if n := count(t, tx, "SELECT count(*) FROM "+table+" WHERE "+column+" = $1", b.tenant); n != 0 {
					t.Errorf("rows of the other tenant = %d, want 0", n)
				}
			})
		})
	}
}

func TestAppCannotInsertForAnotherTenant(t *testing.T) {
	a, b := seed(t), seed(t)
	app := connectAs(t, pgtest.AppRole)

	for name, query := range map[string]string{
		"domain_events":    insertEvent,
		"outbox":           insertOutbox,
		"processed_events": insertProcessed,
		"dead_letters":     insertDeadLetter,
	} {
		t.Run(name, func(t *testing.T) {
			asTenant(t, app, a.tenant, func(tx pgx.Tx) {
				_, err := tx.Exec(t.Context(), query, b.event, b.tenant)
				assertCode(t, err, insufficientPrivilege)
			})
		})
	}
	t.Run("tenants", func(t *testing.T) {
		asTenant(t, app, a.tenant, func(tx pgx.Tx) {
			_, err := tx.Exec(t.Context(), "INSERT INTO tenants (id, name) VALUES (gen_random_uuid(), 'Other')")
			assertCode(t, err, insufficientPrivilege)
		})
	})
}

func TestAppUpdatesOnlyItsOwnDeadLetters(t *testing.T) {
	a, b := seed(t), seed(t)
	asTenant(t, connectAs(t, pgtest.AppRole), a.tenant, func(tx pgx.Tx) {
		const archive = "UPDATE dead_letters SET status = 'archived', resolved_at = now() WHERE event_id = $1"
		if n := exec(t, tx, archive, a.event); n != 1 {
			t.Errorf("own rows updated = %d, want 1", n)
		}
		if n := exec(t, tx, archive, b.event); n != 0 {
			t.Errorf("rows of the other tenant updated = %d, want 0", n)
		}
	})
}

func TestNoTenantMeansNoAccess(t *testing.T) {
	s := seed(t)
	app := connectAs(t, pgtest.AppRole)

	check := func(t *testing.T) {
		if n := count(t, app, "SELECT count(*) FROM domain_events"); n != 0 {
			t.Errorf("visible rows = %d, want 0", n)
		}
		_, err := app.Exec(t.Context(), insertOutbox, s.event, s.tenant)
		assertCode(t, err, insufficientPrivilege)
	}
	t.Run("fresh connection", check)
	// After a tenant transaction the setting reads back as an empty string.
	asTenant(t, app, s.tenant, func(pgx.Tx) {})
	t.Run("reused connection", check)
}

func TestEventsAreAppendOnly(t *testing.T) {
	s := seed(t)
	for _, role := range []string{pgtest.AppRole, pgtest.RelayRole} {
		conn := connectAs(t, role)
		for _, query := range []string{
			"UPDATE domain_events SET payload = '{}'",
			"DELETE FROM domain_events",
			"TRUNCATE domain_events",
		} {
			t.Run(role+" "+query, func(t *testing.T) {
				asTenant(t, conn, s.tenant, func(tx pgx.Tx) {
					_, err := tx.Exec(t.Context(), query)
					assertCode(t, err, insufficientPrivilege)
				})
			})
		}
	}
}

func TestAppCannotChangeDeliveryState(t *testing.T) {
	s := seed(t)
	app := connectAs(t, pgtest.AppRole)
	for _, query := range []string{
		"UPDATE outbox SET status = 'published', published_at = now()",
		"INSERT INTO outbox (event_id, tenant_id, status) VALUES (gen_random_uuid(), gen_random_uuid(), 'dead')",
	} {
		t.Run(query, func(t *testing.T) {
			asTenant(t, app, s.tenant, func(tx pgx.Tx) {
				_, err := tx.Exec(t.Context(), query)
				assertCode(t, err, insufficientPrivilege)
			})
		})
	}
}

func TestRelayDeliversEventsOfAllTenants(t *testing.T) {
	a, b := seed(t), seed(t)
	tx, err := connectAs(t, pgtest.RelayRole).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	events := []string{a.event, b.event}
	locked := exec(t, tx, `SELECT e.payload FROM outbox o JOIN domain_events e USING (event_id)
		WHERE o.status = 'pending' AND o.event_id = ANY ($1::uuid[]) FOR UPDATE OF o SKIP LOCKED`, events)
	if locked != 2 {
		t.Errorf("locked rows = %d, want 2", locked)
	}
	updated := exec(t, tx, `UPDATE outbox SET status = 'published', published_at = now(), attempts = attempts + 1
		WHERE event_id = ANY ($1::uuid[])`, events)
	if updated != 2 {
		t.Errorf("updated rows = %d, want 2", updated)
	}
	exec(t, tx, `INSERT INTO dead_letters (id, event_id, tenant_id, source, reason, attempts)
		VALUES (gen_random_uuid(), $1, $2, 'relay', 'failed', 10)`, a.event, a.tenant)
}

func TestRelayHasNoOtherAccess(t *testing.T) {
	s := seed(t)
	relay := connectAs(t, pgtest.RelayRole)
	for _, query := range []string{
		"SELECT 1 FROM tenants",
		"SELECT 1 FROM processed_events",
		"UPDATE outbox SET tenant_id = tenant_id",
		"UPDATE dead_letters SET status = 'archived', resolved_at = now()",
	} {
		t.Run(query, func(t *testing.T) {
			_, err := relay.Exec(t.Context(), query)
			assertCode(t, err, insufficientPrivilege)
		})
	}
	t.Run("insert event", func(t *testing.T) {
		_, err := relay.Exec(t.Context(), insertEvent, s.event, s.tenant)
		assertCode(t, err, insufficientPrivilege)
	})
}

func TestOutboxTenantMustMatchEventTenant(t *testing.T) {
	a, b := seed(t), seed(t)
	admin := pgtest.ConnectAsAdmin(t)
	exec(t, admin, "DELETE FROM outbox WHERE event_id = $1", a.event)
	_, err := admin.Exec(t.Context(), insertOutbox, a.event, b.tenant)
	assertCode(t, err, foreignKeyViolation)
}

func TestOnlyOneOpenDeadLetterPerFailure(t *testing.T) {
	s := seed(t)
	admin := pgtest.ConnectAsAdmin(t)
	_, err := admin.Exec(t.Context(), insertDeadLetter, s.event, s.tenant)
	assertCode(t, err, uniqueViolation)

	exec(t, admin, "UPDATE dead_letters SET status = 'retried', resolved_at = now() WHERE event_id = $1", s.event)
	exec(t, admin, insertDeadLetter, s.event, s.tenant)
}
