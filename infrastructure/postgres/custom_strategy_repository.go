package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// CustomStrategyRepository implements strategy.CustomStrategies. The rows
// belong to the system tenant: the admin role writes them, the app and ingest
// roles read.
type CustomStrategyRepository struct{}

var _ strategy.CustomStrategies = CustomStrategyRepository{}

type legRecord struct {
	Side       string  `json:"side"`
	Instrument string  `json:"instrument"`
	Ratio      int     `json:"ratio"`
	Strike     string  `json:"strike,omitempty"`
	Value      float64 `json:"value,omitempty"`
	From       int     `json:"from,omitempty"`
	Later      bool    `json:"later,omitempty"`
}

type windowRecord struct {
	Nearest  int `json:"nearest"`
	Typical  int `json:"typical"`
	Farthest int `json:"farthest"`
}

type templateRecord struct {
	Legs          []legRecord   `json:"legs"`
	Regimes       []string      `json:"regimes,omitempty"`
	Brackets      []string      `json:"brackets,omitempty"`
	Direction     string        `json:"direction,omitempty"`
	BeforeResults bool          `json:"before_results,omitempty"`
	Expiry        windowRecord  `json:"expiry"`
	LaterExpiry   *windowRecord `json:"later_expiry,omitempty"`
	TakeProfit    float64       `json:"take_profit,omitempty"`
	StopLoss      float64       `json:"stop_loss,omitempty"`
	ExitSessions  int           `json:"exit_sessions,omitempty"`
}

func recordOf(t strategy.Template) templateRecord {
	r := templateRecord{Direction: string(t.Direction), BeforeResults: t.BeforeResults,
		Expiry:     windowRecord(t.Expiry),
		TakeProfit: t.TakeProfit, StopLoss: t.StopLoss, ExitSessions: t.ExitSessions}
	for _, l := range t.Legs {
		r.Legs = append(r.Legs, legRecord{string(l.Side), string(l.Instrument), l.Ratio, string(l.Strike), l.Value, l.From, l.Later})
	}
	for _, x := range t.Regimes {
		r.Regimes = append(r.Regimes, string(x))
	}
	for _, x := range t.Brackets {
		r.Brackets = append(r.Brackets, string(x))
	}
	if t.LaterExpiry != (strategy.Window{}) {
		r.LaterExpiry = new(windowRecord(t.LaterExpiry))
	}
	return r
}

func (r templateRecord) template() strategy.Template {
	t := strategy.Template{Direction: chart.Direction(r.Direction), BeforeResults: r.BeforeResults, Expiry: strategy.Window(r.Expiry),
		TakeProfit: r.TakeProfit, StopLoss: r.StopLoss, ExitSessions: r.ExitSessions}
	for _, l := range r.Legs {
		t.Legs = append(t.Legs, strategy.LegTemplate{Side: strategy.Side(l.Side), Instrument: strategy.Instrument(l.Instrument), Ratio: l.Ratio,
			Strike: strategy.StrikeRule(l.Strike), Value: l.Value, From: l.From, Later: l.Later})
	}
	for _, x := range r.Regimes {
		t.Regimes = append(t.Regimes, chart.Regime(x))
	}
	for _, x := range r.Brackets {
		t.Brackets = append(t.Brackets, strategy.Bracket(x))
	}
	if r.LaterExpiry != nil {
		t.LaterExpiry = strategy.Window(*r.LaterExpiry)
	}
	return t
}

type customRow struct {
	ID          uuid.UUID
	Key         string
	Name        string
	Description string
	Enabled     bool
	Template    []byte
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (r customRow) custom() (strategy.CustomStrategy, error) {
	var t templateRecord
	if err := json.Unmarshal(r.Template, &t); err != nil {
		return strategy.CustomStrategy{}, fmt.Errorf("read custom strategy %s: %w", r.ID, err)
	}
	return strategy.CustomStrategy{ID: r.ID, Key: strategy.Structure(r.Key), Name: r.Name, Description: r.Description, Enabled: r.Enabled,
		Template: t.template(), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}, nil
}

const customColumns = `id, key, name, description, enabled, template, created_at, updated_at`

// List implements strategy.CustomStrategies, oldest first. The table holds
// at most strategy.MaxCustomStrategies rows.
func (CustomStrategyRepository) List(ctx context.Context) ([]strategy.CustomStrategy, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []customRow
	if err := tx.Raw(`SELECT `+customColumns+` FROM custom_strategies ORDER BY created_at, id LIMIT ?`, strategy.MaxCustomStrategies*2).
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read custom strategies: %w", err)
	}
	out := make([]strategy.CustomStrategy, 0, len(rows))
	for _, r := range rows {
		c, err := r.custom()
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// Get implements strategy.CustomStrategies.
func (CustomStrategyRepository) Get(ctx context.Context, key strategy.Structure) (strategy.CustomStrategy, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return strategy.CustomStrategy{}, err
	}
	var rows []customRow
	if err := tx.Raw(`SELECT `+customColumns+` FROM custom_strategies WHERE key = ?`, string(key)).Scan(&rows).Error; err != nil {
		return strategy.CustomStrategy{}, fmt.Errorf("read custom strategy: %w", err)
	}
	if len(rows) == 0 {
		return strategy.CustomStrategy{}, strategy.ErrCustomNotFound
	}
	return rows[0].custom()
}

// Save implements strategy.CustomStrategies: it creates the strategy or
// changes it. Its key never changes.
func (CustomStrategyRepository) Save(ctx context.Context, c strategy.CustomStrategy) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(recordOf(c.Template))
	if err != nil {
		return err
	}
	saved := tx.Exec(`INSERT INTO custom_strategies (id, tenant_id, key, name, description, enabled, template, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, description = excluded.description, enabled = excluded.enabled,
			template = excluded.template, updated_at = excluded.updated_at
		WHERE custom_strategies.key = excluded.key`,
		c.ID, settings.SystemTenant, string(c.Key), c.Name, c.Description, c.Enabled, string(encoded), c.CreatedAt, c.UpdatedAt)
	if saved.Error != nil {
		return fmt.Errorf("save custom strategy: %w", saved.Error)
	}
	if saved.RowsAffected == 0 {
		return errors.New("save custom strategy: the key of a strategy does not change")
	}
	return nil
}

// Delete implements strategy.CustomStrategies.
func (CustomStrategyRepository) Delete(ctx context.Context, key strategy.Structure) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	deleted := tx.Exec(`DELETE FROM custom_strategies WHERE key = ?`, string(key))
	if deleted.Error != nil {
		return false, fmt.Errorf("delete custom strategy: %w", deleted.Error)
	}
	return deleted.RowsAffected > 0, nil
}
