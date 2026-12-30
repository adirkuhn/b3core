package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// SuggestionRepository implements strategy.Suggestions.
type SuggestionRepository struct{}

var _ strategy.Suggestions = SuggestionRepository{}

type suggestionRow struct {
	ID              uuid.UUID
	UserID          uuid.UUID
	Underlying      string
	Date            time.Time
	Structure       string
	Regime          string
	IvBracket       string
	Season          string
	Expiry          time.Time
	Legs            []byte
	Levels          []byte
	Plan            []byte
	Returns         []byte
	ProbChart       float64
	ProbTheoretical float64
	HistoryWins     *int
	HistoryCases    *int
	HistoryScope    *string
	Outlook         []byte
	Status          string
	CreatedAt       time.Time
}

type triggerRow struct {
	Kind  string  `json:"kind"`
	Price float64 `json:"price"`
	Wins  int     `json:"wins,omitempty"`
	Cases int     `json:"cases,omitempty"`
}

type outlookRow struct {
	Aim      string       `json:"aim"`
	Fit      string       `json:"fit"`
	Reason   string       `json:"reason,omitempty"`
	Now      bool         `json:"now"`
	Trigger  *triggerRow  `json:"trigger,omitempty"`
	Evidence *evidenceRow `json:"evidence,omitempty"`
}

func outlookRowOf(o strategy.Outlook) outlookRow {
	row := outlookRow{Aim: string(o.Aim), Fit: string(o.Fit), Reason: string(o.Reason), Now: o.Now, Evidence: evidenceRowOf(o.Evidence)}
	if t := o.Trigger; t != nil {
		row.Trigger = &triggerRow{Kind: string(t.Kind), Price: t.Price, Wins: t.Wins, Cases: t.Cases}
	}
	return row
}

func (r outlookRow) toDomain() strategy.Outlook {
	o := strategy.Outlook{Aim: strategy.Aim(r.Aim), Fit: strategy.Fit(r.Fit), Reason: chart.Reason(r.Reason), Now: r.Now, Evidence: r.Evidence.toDomain()}
	if t := r.Trigger; t != nil {
		o.Trigger = &strategy.Trigger{Kind: strategy.TriggerKind(t.Kind), Price: t.Price, Wins: t.Wins, Cases: t.Cases}
	}
	return o
}

func (r suggestionRow) toDomain() (strategy.Suggestion, error) {
	legs, err := parseLegs(r.Legs)
	if err != nil {
		return strategy.Suggestion{}, err
	}
	var levels levelsRow
	if err := json.Unmarshal(r.Levels, &levels); err != nil {
		return strategy.Suggestion{}, fmt.Errorf("decode levels: %w", err)
	}
	s := strategy.Suggestion{
		ID: r.ID, UserID: r.UserID, Date: r.Date, Status: strategy.Status(r.Status), CreatedAt: r.CreatedAt,
		Key: strategy.Key{Underlying: r.Underlying, Structure: strategy.Structure(r.Structure), Regime: chart.Regime(r.Regime),
			Bracket: strategy.Bracket(r.IvBracket), Season: strategy.Season(r.Season)},
		Idea: strategy.Idea{Structure: strategy.Structure(r.Structure), Expiry: r.Expiry, Legs: legs, Levels: strategy.Levels(levels),
			ProbChart: r.ProbChart, ProbTheoretical: r.ProbTheoretical},
	}
	if len(r.Plan) > 0 {
		var row planRow
		if err := json.Unmarshal(r.Plan, &row); err != nil {
			return strategy.Suggestion{}, fmt.Errorf("decode plan: %w", err)
		}
		plan, err := row.toDomain()
		if err != nil {
			return strategy.Suggestion{}, err
		}
		s.Plan = &plan
	}
	if len(r.Returns) > 0 {
		var row returnsRow
		if err := json.Unmarshal(r.Returns, &row); err != nil {
			return strategy.Suggestion{}, fmt.Errorf("decode returns: %w", err)
		}
		s.Returns = new(strategy.Returns(row))
	}
	if len(r.Outlook) > 0 {
		var row outlookRow
		if err := json.Unmarshal(r.Outlook, &row); err != nil {
			return strategy.Suggestion{}, fmt.Errorf("decode outlook: %w", err)
		}
		s.Outlook = new(row.toDomain())
	}
	if r.HistoryCases != nil {
		s.History = &strategy.History{Wins: *r.HistoryWins, Cases: *r.HistoryCases, Scope: strategy.Scope(*r.HistoryScope)}
	}
	return s, nil
}

func toSuggestions(rows []suggestionRow) ([]strategy.Suggestion, error) {
	found := make([]strategy.Suggestion, len(rows))
	for i, r := range rows {
		s, err := r.toDomain()
		if err != nil {
			return nil, err
		}
		found[i] = s
	}
	return found, nil
}

// Add implements strategy.Suggestions.
func (SuggestionRepository) Add(ctx context.Context, tenantID uuid.UUID, s strategy.Suggestion) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	legs, err := json.Marshal(legRows(s.Legs))
	if err != nil {
		return false, err
	}
	levels, err := json.Marshal(levelsRow(s.Levels))
	if err != nil {
		return false, err
	}
	var plan, returns *string
	if s.Plan != nil {
		b, err := json.Marshal(planRowOf(*s.Plan))
		if err != nil {
			return false, err
		}
		plan = new(string(b))
	}
	if s.Returns != nil {
		b, err := json.Marshal(returnsRow(*s.Returns))
		if err != nil {
			return false, err
		}
		returns = new(string(b))
	}
	var outlook *string
	if s.Outlook != nil {
		b, err := json.Marshal(outlookRowOf(*s.Outlook))
		if err != nil {
			return false, err
		}
		outlook = new(string(b))
	}
	var wins, cases *int
	var scope *string
	if h := s.History; h != nil {
		wins, cases, scope = &h.Wins, &h.Cases, new(string(h.Scope))
	}
	added := tx.Exec(`INSERT INTO suggestions (id, tenant_id, user_id, underlying, date, structure, regime, iv_bracket, season, expiry,
			legs, levels, plan, returns, prob_chart, prob_theoretical, history_wins, history_cases, history_scope, created_at, outlook)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?::jsonb, ?::jsonb, ?::jsonb, ?, ?, ?, ?, ?, ?, ?::jsonb)
		ON CONFLICT (user_id, underlying, date, structure) WHERE structure <> 'custom' DO NOTHING`,
		s.ID, tenantID, s.UserID, s.Underlying, s.Date, s.Key.Structure, s.Regime, s.Bracket, s.Season, s.Expiry,
		string(legs), string(levels), plan, returns, s.ProbChart, s.ProbTheoretical, wins, cases, scope, s.CreatedAt, outlook)
	if added.Error != nil {
		return false, fmt.Errorf("add suggestion: %w", added.Error)
	}
	return added.RowsAffected == 1, nil
}

// CountCustom implements strategy.Suggestions.
func (SuggestionRepository) CountCustom(ctx context.Context, userID uuid.UUID, underlying string, date time.Time) (int, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return 0, err
	}
	var n int
	err = tx.Raw("SELECT count(*) FROM suggestions WHERE user_id = ? AND underlying = ? AND date = ? AND structure = 'custom'", userID, underlying, date).Scan(&n).Error
	if err != nil {
		return 0, fmt.Errorf("count custom strategies: %w", err)
	}
	return n, nil
}

// historyRate is the share of past winners; NULL without cases sorts last.
const historyRate = "history_wins::float8 / NULLIF(history_cases, 0) DESC NULLS LAST"

// suggestionOrders is the allowlist of the orders of a list. The ties of
// each follow strategy.SortByOdds.
var suggestionOrders = map[strategy.Odds]string{
	"":                     "id DESC",
	strategy.ByTheoretical: "prob_theoretical DESC, " + historyRate + ", prob_chart DESC, id DESC",
	strategy.ByHistorical:  historyRate + ", prob_theoretical DESC, prob_chart DESC, id DESC",
	strategy.ByChart:       "prob_chart DESC, prob_theoretical DESC, " + historyRate + ", id DESC",
}

// OfDay implements strategy.Suggestions.
func (SuggestionRepository) OfDay(ctx context.Context, userID uuid.UUID, underlying string, date time.Time) ([]strategy.Suggestion, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []suggestionRow
	err = tx.Raw("SELECT * FROM suggestions WHERE user_id = ? AND underlying = ? AND date = ? AND structure <> 'custom' ORDER BY id", userID, underlying, date).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return toSuggestions(rows)
}

// List implements strategy.Suggestions.
func (SuggestionRepository) List(ctx context.Context, userID uuid.UUID, f strategy.Filter) ([]strategy.Suggestion, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	order, ok := suggestionOrders[f.Odds]
	if !ok {
		return nil, fmt.Errorf("list suggestions: unknown order %q", f.Odds)
	}
	query := tx.Table("suggestions").Where("user_id = ?", userID).Order(order).Offset(f.Offset).Limit(f.Limit)
	if f.Status != "" {
		query = query.Where("status = ?", f.Status)
	}
	if f.Before.Valid {
		query = query.Where("id < ?", f.Before.UUID)
	}
	var rows []suggestionRow
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return toSuggestions(rows)
}

// Find implements strategy.Suggestions.
func (SuggestionRepository) Find(ctx context.Context, userID, id uuid.UUID) (strategy.Suggestion, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return strategy.Suggestion{}, err
	}
	var row suggestionRow
	found := tx.Raw("SELECT * FROM suggestions WHERE user_id = ? AND id = ?", userID, id).Scan(&row)
	if found.Error != nil {
		return strategy.Suggestion{}, found.Error
	}
	if found.RowsAffected == 0 {
		return strategy.Suggestion{}, strategy.ErrNotFound
	}
	return row.toDomain()
}

// Decide implements strategy.Suggestions.
func (SuggestionRepository) Decide(ctx context.Context, userID, id uuid.UUID, status strategy.Status) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	changed := tx.Exec("UPDATE suggestions SET status = ? WHERE user_id = ? AND id = ? AND status = 'open'", status, userID, id)
	if changed.Error == nil && changed.RowsAffected == 0 {
		return strategy.ErrNotOpen
	}
	return changed.Error
}

// Histories implements strategy.Suggestions.
func (SuggestionRepository) Histories(ctx context.Context, userID uuid.UUID, key strategy.Key) ([]strategy.History, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var row struct{ SameWins, Same, SeasonWins, Season, AssetWins, Asset int }
	err = tx.Raw(`WITH cases AS (
			SELECT underlying = @underlying AS same_asset, season = @season AS same_season, profit > 0 AS won FROM strategy_scenarios
			WHERE structure = @structure AND regime = @regime AND iv_bracket = @bracket AND profit IS NOT NULL
			UNION ALL
			SELECT s.underlying = @underlying, s.season = @season, t.exit_price > t.entry_price
			FROM trades t JOIN suggestions s ON s.id = t.suggestion_id
			WHERE t.user_id = @user AND t.closed_on IS NOT NULL AND s.structure = @structure AND s.regime = @regime AND s.iv_bracket = @bracket)
		SELECT count(*) FILTER (WHERE same_asset AND same_season AND won) AS same_wins, count(*) FILTER (WHERE same_asset AND same_season) AS same,
			count(*) FILTER (WHERE same_asset AND won) AS season_wins, count(*) FILTER (WHERE same_asset) AS season,
			count(*) FILTER (WHERE won) AS asset_wins, count(*) AS asset
		FROM cases`, map[string]any{"underlying": key.Underlying, "season": key.Season, "structure": key.Structure,
		"regime": key.Regime, "bracket": key.Bracket, "user": userID}).Scan(&row).Error
	if err != nil {
		return nil, fmt.Errorf("count cases: %w", err)
	}
	return []strategy.History{
		{Wins: row.SameWins, Cases: row.Same, Scope: strategy.SameSituation},
		{Wins: row.SeasonWins, Cases: row.Season, Scope: strategy.AnySeason},
		{Wins: row.AssetWins, Cases: row.Asset, Scope: strategy.AnyAsset},
	}, nil
}
