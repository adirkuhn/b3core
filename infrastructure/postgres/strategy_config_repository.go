package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// StrategyConfigRepository implements strategy.Configs. The rows belong to the
// system tenant: the admin role writes them, the app and ingest roles read.
type StrategyConfigRepository struct{}

var _ strategy.Configs = StrategyConfigRepository{}

// All implements strategy.Configs.
func (StrategyConfigRepository) All(ctx context.Context) (map[strategy.Structure]strategy.Config, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Structure  string
		Enabled    bool
		Parameters []byte
	}
	if err := tx.Raw(`SELECT structure, enabled, parameters FROM strategy_configs`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read strategy configs: %w", err)
	}
	out := make(map[strategy.Structure]strategy.Config, len(rows))
	for _, r := range rows {
		c := strategy.Config{Structure: strategy.Structure(r.Structure), Enabled: r.Enabled}
		if err := json.Unmarshal(r.Parameters, &c.Parameters); err != nil {
			return nil, fmt.Errorf("read strategy config %s: %w", r.Structure, err)
		}
		out[c.Structure] = c
	}
	return out, nil
}

// Save implements strategy.Configs.
func (StrategyConfigRepository) Save(ctx context.Context, c strategy.Config) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	parameters := c.Parameters
	if parameters == nil {
		parameters = map[string]float64{}
	}
	encoded, err := json.Marshal(parameters)
	if err != nil {
		return err
	}
	err = tx.Exec(`INSERT INTO strategy_configs (structure, tenant_id, enabled, parameters) VALUES (?, ?, ?, ?::jsonb)
		ON CONFLICT (structure) DO UPDATE SET enabled = excluded.enabled, parameters = excluded.parameters, updated_at = now()`,
		string(c.Structure), settings.SystemTenant, c.Enabled, string(encoded)).Error
	if err != nil {
		return fmt.Errorf("save strategy config: %w", err)
	}
	return nil
}

// Remove implements strategy.Configs.
func (StrategyConfigRepository) Remove(ctx context.Context, s strategy.Structure) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	removed := tx.Exec(`DELETE FROM strategy_configs WHERE structure = ?`, string(s))
	if removed.Error != nil {
		return false, fmt.Errorf("remove strategy config: %w", removed.Error)
	}
	return removed.RowsAffected > 0, nil
}
