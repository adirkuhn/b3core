package postgres_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"testing"

	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/infrastructure/crypto"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestSettingsRepository(t *testing.T) {
	box, err := crypto.NewSecretBox(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(pgtest.RoleDSN(t, pgtest.AdminRole))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pgtest.ConnectAsAdmin(t).Exec(t.Context(), "DELETE FROM system_configs"); err != nil {
		t.Fatal(err)
	}
	repository := postgres.NewSettingsRepository(box)
	inSystem := func(fn func(context.Context) error) {
		t.Helper()
		if err := postgres.NewTransactor(db).WithTenant(t.Context(), settings.SystemTenant, fn); err != nil {
			t.Fatal(err)
		}
	}
	save := func(key, value string) {
		t.Helper()
		d, err := settings.Find(key)
		if err != nil {
			t.Fatal(err)
		}
		inSystem(func(ctx context.Context) error { return repository.Save(ctx, d, value) })
	}
	save(settings.GoogleClientID, "first")
	save(settings.GoogleClientID, "client")
	save(settings.GoogleClientSecret, "top-secret")

	inSystem(func(ctx context.Context) error {
		all, err := repository.All(ctx)
		if len(all) != 2 || all[settings.GoogleClientID] != "client" || all[settings.GoogleClientSecret] != "top-secret" {
			t.Errorf("All() = %v", all)
		}
		return err
	})
	var raw []byte
	if err := pgtest.ConnectAsAdmin(t).QueryRow(t.Context(),
		"SELECT secret FROM system_configs WHERE key = $1", settings.GoogleClientSecret).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || bytes.Contains(raw, []byte("top-secret")) {
		t.Errorf("stored secret = %q, want it encrypted", raw)
	}
	for _, want := range []bool{true, false} {
		inSystem(func(ctx context.Context) error {
			existed, err := repository.Delete(ctx, settings.GoogleClientID)
			if existed != want {
				t.Errorf("Delete() = %v, want %v", existed, want)
			}
			return err
		})
	}
}
