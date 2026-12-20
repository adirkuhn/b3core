package postgres_test

import (
	"strings"
	"testing"

	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

// Without a limit, a burst of requests could use up all server connections.
func TestOpenLimitsConnections(t *testing.T) {
	db, err := postgres.Open(pgtest.RoleDSN(t, pgtest.AppRole))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	if pool.Stats().MaxOpenConnections <= 0 {
		t.Error("the connection pool has no limit")
	}
}

func TestOpenErrorsHideThePassword(t *testing.T) {
	for _, dsn := range []string{
		"postgres://user:s3cret@127.0.0.1:1/db",
		"postgres://user:s3cret@127.0.0.1:bad/db",
		"postgres://user:s3cret%zz@127.0.0.1/db",
		"postgres://user:s3cret/x@127.0.0.1/db",
	} {
		_, err := postgres.Open(dsn)
		if err == nil || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("error = %v, want one without the password", err)
		}
	}
}
