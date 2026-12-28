package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestCustomStrategiesBelongToThePlatform(t *testing.T) {
	exec(t, pgtest.ConnectAsAdmin(t), "DELETE FROM custom_strategies")
	var repo postgres.CustomStrategyRepository
	id := uuid.New()
	at := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	c := strategy.CustomStrategy{ID: id, Key: strategy.NewCustomKey(id), Name: "Put ratio", Description: "1x2", Enabled: true,
		CreatedAt: at, UpdatedAt: at, Template: strategy.Template{
			Legs: []strategy.LegTemplate{
				{Side: strategy.Buy, Instrument: strategy.Put, Ratio: 1, Strike: strategy.ByDelta, Value: 0.4},
				{Side: strategy.Sell, Instrument: strategy.Put, Ratio: 2, Strike: strategy.FromLeg, From: 0, Value: -0.05, Later: true},
			},
			Regimes: []chart.Regime{chart.Downtrend}, Brackets: []strategy.Bracket{strategy.High}, Direction: chart.Bearish, BeforeResults: true,
			Expiry: strategy.Window{Nearest: 10, Typical: 21, Farthest: 45}, LaterExpiry: strategy.Window{Nearest: 5, Typical: 21, Farthest: 60},
			TakeProfit: 0.5, StopLoss: 0.4, ExitSessions: 3,
		}}
	admin := asSystem(t, pgtest.AdminRole)
	admin(func(ctx context.Context) error { return repo.Save(ctx, c) })
	c.Name, c.Enabled, c.UpdatedAt = "Put ratio 1x2", false, at.Add(time.Hour)
	admin(func(ctx context.Context) error { return repo.Save(ctx, c) })
	// The key of a strategy never changes.
	changed := c
	changed.Key = "custom_abcdefgh"
	admin(func(ctx context.Context) error {
		if err := repo.Save(ctx, changed); err == nil {
			t.Error("the key changed")
		}
		return nil
	})
	for _, role := range []string{pgtest.AppRole, pgtest.IngestRole} {
		asSystem(t, role)(func(ctx context.Context) error {
			all, err := repo.List(ctx)
			if err != nil {
				return err
			}
			if len(all) != 1 || !reflect.DeepEqual(all[0].Template, c.Template) || all[0].Name != c.Name || all[0].Enabled || all[0].Key != c.Key {
				t.Errorf("%s reads %+v", role, all)
			}
			got, err := repo.Get(ctx, c.Key)
			if err != nil || got.ID != id {
				t.Errorf("get = %+v, %v", got, err)
			}
			if _, err := repo.Get(ctx, "custom_zzzzzzzz"); !errors.Is(err, strategy.ErrCustomNotFound) {
				t.Errorf("unknown = %v", err)
			}
			return nil
		})
	}
	other := postgres.NewTransactor(openAs(t, pgtest.AppRole))
	if err := other.WithTenant(t.Context(), uuid.New(), func(ctx context.Context) error {
		all, err := repo.List(ctx)
		if err != nil || len(all) != 0 {
			t.Errorf("another tenant reads %v, %v", all, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := other.WithTenant(t.Context(), uuid.New(), func(ctx context.Context) error { return repo.Save(ctx, c) }); err == nil {
		t.Error("the app role saved a custom strategy")
	}
	admin(func(ctx context.Context) error {
		deleted, err := repo.Delete(ctx, c.Key)
		if err != nil || !deleted {
			t.Errorf("delete = %v, %v", deleted, err)
		}
		deleted, err = repo.Delete(ctx, c.Key)
		if err != nil || deleted {
			t.Errorf("delete again = %v, %v", deleted, err)
		}
		return nil
	})
}

func TestTheRecordsCountTheIdeasAndTheWinsOfEachStrategy(t *testing.T) {
	owner := pgtest.ConnectAsAdmin(t)
	exec(t, owner, "DELETE FROM strategy_scenarios")
	exec(t, owner, `INSERT INTO assets (ticker, isin, name, class, kind) VALUES ('RCRD4', 'BRRCRD', 'RCRD', 'PN', 'stock') ON CONFLICT DO NOTHING`)
	add := func(date, structure string, settled bool, profit any, idea bool) {
		var prob any
		if idea {
			prob = 0.5
		}
		exec(t, owner, `INSERT INTO strategy_scenarios (underlying, date, structure, regime, iv_bracket, season, expiry, legs, settled, profit, prob_theoretical)
			VALUES ('RCRD4', $1, $2, 'range', 'low', 'ordinary', '2027-06-18', '[]', $3, $4, $5)`, date, structure, settled, profit, prob)
	}
	add("2026-12-01", "short_put", true, 1.5, true)
	add("2026-12-02", "short_put", true, -0.5, true)
	add("2026-12-03", "short_put", true, nil, false)
	add("2026-12-18", "short_put", false, nil, true)
	add("2026-12-18", "custom_abcdefgh", false, nil, true)
	add("2026-12-19", "box", false, nil, false)
	asSystem(t, pgtest.AdminRole)(func(ctx context.Context) error {
		session, counts, err := postgres.ScenarioRepository{}.Records(ctx)
		if err != nil {
			return err
		}
		if session.Format(time.DateOnly) != "2026-12-18" {
			t.Errorf("session = %v", session)
		}
		if got := counts["short_put"]; got != (strategy.Record{Ideas: 1, Settled: 2, Won: 1}) {
			t.Errorf("short put = %+v", got)
		}
		if got := counts["custom_abcdefgh"]; got.Ideas != 1 || got.Settled != 0 {
			t.Errorf("custom = %+v", got)
		}
		if got := counts["box"]; got.Ideas != 0 {
			t.Errorf("box = %+v", got)
		}
		return nil
	})
	exec(t, owner, "DELETE FROM strategy_scenarios WHERE underlying = 'RCRD4'")
}
