package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
)

func TestStrategyConfigsBelongToThePlatform(t *testing.T) {
	exec(t, pgtest.ConnectAsAdmin(t), "DELETE FROM strategy_configs")
	var repo postgres.StrategyConfigRepository
	admin := asSystem(t, pgtest.AdminRole)
	admin(func(ctx context.Context) error {
		if err := repo.Save(ctx, strategy.Config{Structure: strategy.ShortStrangle, Enabled: false}); err != nil {
			return err
		}
		if err := repo.Save(ctx, strategy.Config{Structure: strategy.IronCondor, Enabled: true, Parameters: map[string]float64{"x": 0.3}}); err != nil {
			return err
		}
		// A second save replaces the first.
		return repo.Save(ctx, strategy.Config{Structure: strategy.IronCondor, Enabled: true, Parameters: map[string]float64{"x": 0.25}})
	})
	for _, role := range []string{pgtest.AppRole, pgtest.IngestRole} {
		asSystem(t, role)(func(ctx context.Context) error {
			all, err := repo.All(ctx)
			if err != nil {
				return err
			}
			if len(all) != 2 || all[strategy.ShortStrangle].Enabled || all[strategy.IronCondor].Parameters["x"] != 0.25 {
				t.Errorf("%s reads %+v", role, all)
			}
			return nil
		})
	}
	// Another tenant reads nothing, and cannot write.
	other := postgres.NewTransactor(openAs(t, pgtest.AppRole))
	err := other.WithTenant(t.Context(), uuid.New(), func(ctx context.Context) error {
		all, err := repo.All(ctx)
		if err != nil || len(all) != 0 {
			t.Errorf("another tenant reads %v, %v", all, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = other.WithTenant(t.Context(), uuid.New(), func(ctx context.Context) error {
		return repo.Save(ctx, strategy.Config{Structure: strategy.Box, Enabled: false})
	})
	if err == nil {
		t.Error("the app role saved a strategy config")
	}
	admin(func(ctx context.Context) error {
		removed, err := repo.Remove(ctx, strategy.ShortStrangle)
		if err != nil || !removed {
			t.Errorf("remove = %v, %v", removed, err)
		}
		if removed, err = repo.Remove(ctx, strategy.ShortStrangle); err != nil || removed {
			t.Errorf("remove again = %v, %v", removed, err)
		}
		all, err := repo.All(ctx)
		if len(all) != 1 {
			t.Errorf("after remove %v", all)
		}
		return err
	})
}
