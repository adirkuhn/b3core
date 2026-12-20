package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// ScenarioRepository implements strategy.Scenarios.
type ScenarioRepository struct{}

var _ strategy.Scenarios = ScenarioRepository{}

// MissingSessions implements strategy.Scenarios.
func (ScenarioRepository) MissingSessions(ctx context.Context, earlier, limit int) ([]time.Time, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var dates []time.Time
	return dates, tx.Raw(`SELECT date FROM (SELECT DISTINCT date FROM daily_bars ORDER BY date OFFSET ?) d
		WHERE NOT EXISTS (SELECT 1 FROM strategy_scenarios s WHERE s.date = d.date)
		ORDER BY date LIMIT ?`, earlier, limit).Scan(&dates).Error
}

// Optionable implements strategy.Scenarios.
func (ScenarioRepository) Optionable(ctx context.Context, date time.Time) ([]string, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var tickers []string
	return tickers, tx.Raw("SELECT ticker FROM daily_bars WHERE date = ? AND volatility IS NOT NULL ORDER BY ticker", date).Scan(&tickers).Error
}

// Save implements strategy.Scenarios.
func (ScenarioRepository) Save(ctx context.Context, scenarios []strategy.Scenario) error {
	type row struct {
		Underlying string   `json:"underlying"`
		Date       string   `json:"date"`
		Structure  string   `json:"structure"`
		Regime     string   `json:"regime"`
		Bracket    string   `json:"iv_bracket"`
		Season     string   `json:"season"`
		Expiry     string   `json:"expiry"`
		Legs       []legRow `json:"legs"`
	}
	rows := make([]row, len(scenarios))
	for i, s := range scenarios {
		rows[i] = row{s.Underlying, s.Date.Format(time.DateOnly), string(s.Structure), string(s.Regime), string(s.Bracket),
			string(s.Season), s.Expiry.Format(time.DateOnly), legRows(s.Legs)}
	}
	err := execJSON(ctx, `INSERT INTO strategy_scenarios (underlying, date, structure, regime, iv_bracket, season, expiry, legs)
		SELECT * FROM json_to_recordset(?::json) AS r(underlying text, date date, structure text, regime text, iv_bracket text,
			season text, expiry date, legs jsonb)
		ON CONFLICT DO NOTHING`, rows)
	if err != nil {
		return fmt.Errorf("save scenarios: %w", err)
	}
	return nil
}

// Expired implements strategy.Scenarios.
func (ScenarioRepository) Expired(ctx context.Context, limit int) ([]strategy.Scenario, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Underlying, Structure, Regime, IvBracket, Season string
		Date, Expiry                                     time.Time
		Legs                                             []byte
	}
	err = tx.Raw(`SELECT underlying, date, structure, regime, iv_bracket, season, expiry, legs FROM strategy_scenarios
		WHERE NOT settled AND expiry <= (SELECT max(date) FROM daily_bars)
		ORDER BY underlying, expiry, date, structure LIMIT ?`, limit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("load expired scenarios: %w", err)
	}
	scenarios := make([]strategy.Scenario, len(rows))
	for i, r := range rows {
		legs, err := parseLegs(r.Legs)
		if err != nil {
			return nil, err
		}
		scenarios[i] = strategy.Scenario{Date: r.Date, Expiry: r.Expiry, Legs: legs,
			Key: strategy.Key{Underlying: r.Underlying, Structure: strategy.Structure(r.Structure), Regime: chart.Regime(r.Regime),
				Bracket: strategy.Bracket(r.IvBracket), Season: strategy.Season(r.Season)}}
	}
	return scenarios, nil
}

// Settle implements strategy.Scenarios.
func (ScenarioRepository) Settle(ctx context.Context, outcomes []strategy.Outcome) error {
	type row struct {
		Underlying string   `json:"underlying"`
		Date       string   `json:"date"`
		Structure  string   `json:"structure"`
		Profit     *float64 `json:"profit"`
	}
	rows := make([]row, len(outcomes))
	for i, o := range outcomes {
		rows[i] = row{o.Underlying, o.Date.Format(time.DateOnly), string(o.Structure), o.Profit}
	}
	err := execJSON(ctx, `UPDATE strategy_scenarios s SET settled = true, profit = r.profit
		FROM json_to_recordset(?::json) AS r(underlying text, date date, structure text, profit float8)
		WHERE s.underlying = r.underlying AND s.date = r.date AND s.structure = r.structure`, rows)
	if err != nil {
		return fmt.Errorf("settle scenarios: %w", err)
	}
	return nil
}
