package postgres

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// Sealer encrypts secrets and binds them to a name.
type Sealer interface {
	Seal(name string, secret []byte) []byte
	Open(name string, sealed []byte) ([]byte, error)
}

// SettingsRepository implements settings.Repository.
type SettingsRepository struct {
	sealer Sealer
}

var _ settings.Repository = SettingsRepository{}

// NewSettingsRepository returns a repository that encrypts secrets.
func NewSettingsRepository(sealer Sealer) SettingsRepository {
	return SettingsRepository{sealer: sealer}
}

// binary is one bytea value, or NULL when it is empty.
type binary []byte

// Value implements driver.Valuer.
func (b binary) Value() (driver.Value, error) {
	if b == nil {
		return nil, nil
	}
	return []byte(b), nil
}

// All implements settings.Repository.
func (r SettingsRepository) All(ctx context.Context) (map[string]string, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Key    string
		Value  []byte
		Secret []byte
	}
	if err := tx.Raw("SELECT key, value, secret FROM system_configs").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		var value string
		if row.Secret != nil {
			secret, err := r.sealer.Open(row.Key, row.Secret)
			if err != nil {
				return nil, fmt.Errorf("setting %s: %w", row.Key, err)
			}
			value = string(secret)
		} else if err := json.Unmarshal(row.Value, &value); err != nil {
			return nil, fmt.Errorf("setting %s: %w", row.Key, err)
		}
		values[row.Key] = value
	}
	return values, nil
}

// Save implements settings.Repository.
func (r SettingsRepository) Save(ctx context.Context, d settings.Definition, value string) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	var plain *string
	var secret binary
	if d.Secret {
		secret = r.sealer.Seal(d.Key, []byte(value))
	} else {
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		text := string(encoded)
		plain = &text
	}
	err = tx.Exec(`INSERT INTO system_configs (key, tenant_id, value, secret) VALUES (?, ?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, secret = excluded.secret, updated_at = now()`,
		d.Key, settings.SystemTenant, plain, secret).Error
	if err != nil {
		return fmt.Errorf("save setting %s: %w", d.Key, err)
	}
	return nil
}

// Delete implements settings.Repository.
func (SettingsRepository) Delete(ctx context.Context, key string) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	deleted := tx.Exec("DELETE FROM system_configs WHERE key = ?", key)
	return deleted.RowsAffected > 0, deleted.Error
}
