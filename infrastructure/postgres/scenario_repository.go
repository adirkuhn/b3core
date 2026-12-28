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

// MissingSessions implements strategy.Scenarios. The newest session comes
// first, so that its ideas do not wait for a long backfill.
func (ScenarioRepository) MissingSessions(ctx context.Context, earlier, limit int) ([]time.Time, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var dates []time.Time
	return dates, tx.Raw(`SELECT date FROM (SELECT DISTINCT date FROM daily_bars ORDER BY date OFFSET ?) d
		WHERE NOT EXISTS (SELECT 1 FROM strategy_scenarios s WHERE s.date = d.date)
		ORDER BY date = (SELECT max(date) FROM daily_bars) DESC, date LIMIT ?`, earlier, limit).Scan(&dates).Error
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
		// The idea, absent for scenarios without one.
		Levels          *levelsRow  `json:"levels"`
		Plan            *planRow    `json:"plan"`
		Returns         *returnsRow `json:"returns"`
		ProbChart       *float64    `json:"prob_chart"`
		ProbTheoretical *float64    `json:"prob_theoretical"`
	}
	rows := make([]row, len(scenarios))
	for i, s := range scenarios {
		rows[i] = row{Underlying: s.Underlying, Date: s.Date.Format(time.DateOnly), Structure: string(s.Structure), Regime: string(s.Regime),
			Bracket: string(s.Bracket), Season: string(s.Season), Expiry: s.Expiry.Format(time.DateOnly), Legs: legRows(s.Legs)}
		if idea := s.Idea; idea != nil {
			rows[i].Levels = new(levelsRow(idea.Levels))
			if idea.Plan != nil {
				rows[i].Plan = new(planRowOf(*idea.Plan))
			}
			if idea.Returns != nil {
				rows[i].Returns = new(returnsRow(*idea.Returns))
			}
			rows[i].ProbChart, rows[i].ProbTheoretical = new(idea.ProbChart), new(idea.ProbTheoretical)
		}
	}
	err := execJSON(ctx, `INSERT INTO strategy_scenarios (underlying, date, structure, regime, iv_bracket, season, expiry, legs,
			levels, plan, returns, prob_chart, prob_theoretical)
		SELECT * FROM json_to_recordset(?::json) AS r(underlying text, date date, structure text, regime text, iv_bracket text,
			season text, expiry date, legs jsonb, levels jsonb, plan jsonb, returns jsonb, prob_chart double precision,
			prob_theoretical double precision)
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

// ideaOrders is the allowlist of the orders of the ideas of the market.
var ideaOrders = map[strategy.Odds]string{
	"":                     "prob_theoretical DESC, prob_chart DESC",
	strategy.ByTheoretical: "prob_theoretical DESC, prob_chart DESC",
	strategy.ByChart:       "prob_chart DESC, prob_theoretical DESC",
}

// Latest implements strategy.Scenarios.
func (ScenarioRepository) Latest(ctx context.Context, f strategy.IdeaFilter) ([]strategy.Scenario, int, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, 0, err
	}
	order, ok := ideaOrders[f.Odds]
	if !ok {
		return nil, 0, fmt.Errorf("list ideas: unknown order %q", f.Odds)
	}
	const where = `FROM strategy_scenarios
		WHERE prob_theoretical IS NOT NULL
			AND date = (SELECT max(date) FROM strategy_scenarios WHERE prob_theoretical IS NOT NULL)
			AND (? = '' OR structure = ?) AND (? = '' OR underlying = ?)`
	args := []any{string(f.Structure), string(f.Structure), f.Underlying, f.Underlying}
	var total int64
	if err := tx.Raw("SELECT count(*) "+where, args...).Scan(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count ideas: %w", err)
	}
	var rows []ideaRow
	err = tx.Raw(`SELECT `+ideaColumns+` `+where+`
		ORDER BY structure = 'rate_trade', `+order+`, underlying, structure OFFSET ? LIMIT ?`, append(args, f.Offset, f.Limit)...).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list ideas: %w", err)
	}
	out, err := ideasOf(rows)
	return out, int(total), err
}

// Ideas returns the ideas of some shares made after a session, one for each
// structure, by share and structure.
func (ScenarioRepository) Ideas(ctx context.Context, date time.Time, underlyings []string) ([]strategy.Scenario, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []ideaRow
	err = tx.Raw(`SELECT `+ideaColumns+` FROM strategy_scenarios
		WHERE prob_theoretical IS NOT NULL AND date = ? AND underlying IN (SELECT json_array_elements_text(?::json))
		ORDER BY underlying, structure`, date, *tickerList(append([]string{}, underlyings...))).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read ideas of a session: %w", err)
	}
	return ideasOf(rows)
}

const ideaColumns = "underlying, date, structure, regime, iv_bracket, season, expiry, legs, levels, plan, returns, prob_chart, prob_theoretical"

type ideaRow struct {
	Underlying, Structure, Regime, IvBracket, Season string
	Date, Expiry                                     time.Time
	Legs, Levels, Plan, Returns                      []byte
	ProbChart, ProbTheoretical                       float64
}

func ideasOf(rows []ideaRow) ([]strategy.Scenario, error) {
	out := make([]strategy.Scenario, len(rows))
	for i, r := range rows {
		// The columns of a suggestion read the same way.
		s, err := suggestionRow{Underlying: r.Underlying, Date: r.Date, Structure: r.Structure, Regime: r.Regime, IvBracket: r.IvBracket,
			Season: r.Season, Expiry: r.Expiry, Legs: r.Legs, Levels: r.Levels, Plan: r.Plan, Returns: r.Returns,
			ProbChart: r.ProbChart, ProbTheoretical: r.ProbTheoretical}.toDomain()
		if err != nil {
			return nil, err
		}
		out[i] = strategy.Scenario{Key: s.Key, Date: s.Date, Expiry: s.Expiry, Legs: s.Legs, Idea: &s.Idea}
	}
	return out, nil
}

// Records implements strategy.Records. It reads the whole table once, for the
// catalog of the admin: the ideas of the latest session with ideas, and the
// scenarios settled with a known profit.
func (ScenarioRepository) Records(ctx context.Context) (time.Time, map[strategy.Structure]strategy.Record, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return time.Time{}, nil, err
	}
	var latest []struct{ Date *time.Time }
	if err := tx.Raw(`SELECT max(date) AS date FROM strategy_scenarios WHERE prob_theoretical IS NOT NULL`).Scan(&latest).Error; err != nil {
		return time.Time{}, nil, fmt.Errorf("read the latest ideas: %w", err)
	}
	var session time.Time
	if len(latest) == 1 && latest[0].Date != nil {
		session = *latest[0].Date
	}
	var rows []struct {
		Structure           string
		Ideas, Settled, Won int
	}
	if err := tx.Raw(`SELECT structure,
			count(*) FILTER (WHERE date = ? AND prob_theoretical IS NOT NULL) AS ideas,
			count(profit) AS settled,
			count(*) FILTER (WHERE profit > 0) AS won
		FROM strategy_scenarios GROUP BY structure ORDER BY structure LIMIT 1000`, session).Scan(&rows).Error; err != nil {
		return time.Time{}, nil, fmt.Errorf("count the scenarios: %w", err)
	}
	out := make(map[strategy.Structure]strategy.Record, len(rows))
	for _, r := range rows {
		out[strategy.Structure(r.Structure)] = strategy.Record{Ideas: r.Ideas, Settled: r.Settled, Won: r.Won}
	}
	return session, out, nil
}
