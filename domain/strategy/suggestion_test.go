package strategy_test

import (
	"testing"

	"github.com/adirkuhn/b3core/domain/strategy"
)

func TestChooseHistory(t *testing.T) {
	few, season, asset := strategy.History{Wins: 19, Cases: 19}, strategy.History{Wins: 5, Cases: 20, Scope: strategy.AnySeason}, strategy.History{Wins: 90, Cases: 100}
	if got := strategy.ChooseHistory([]strategy.History{few, season, asset}); got == nil || *got != season || got.Rate() != 0.25 {
		t.Errorf("got %+v", got)
	}
	if got := strategy.ChooseHistory([]strategy.History{few, few, few}); got != nil {
		t.Errorf("19 cases are too few, got %+v", got)
	}
}
