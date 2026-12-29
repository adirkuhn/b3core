package memory_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/infrastructure/memory"
)

func TestTheLiveIdeasAreKeptByUserAndShareWithinABound(t *testing.T) {
	keep := memory.NewLiveIdeas(2)
	a, b := uuid.New(), uuid.New()
	at := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	keep.Keep(a, "PETR4", appstrategy.LiveIdeas{Spot: 41}, at)
	keep.Keep(b, "PETR4", appstrategy.LiveIdeas{Spot: 42}, at.Add(time.Second))
	if got, when, ok := keep.Kept(a, "PETR4"); !ok || got.Spot != 41 || !when.Equal(at) {
		t.Errorf("Kept(a) = %+v %v %v", got, when, ok)
	}
	if _, _, ok := keep.Kept(a, "VALE3"); ok {
		t.Error("another share")
	}
	// A third pushes out the one kept first.
	keep.Keep(a, "VALE3", appstrategy.LiveIdeas{Spot: 60}, at.Add(2*time.Second))
	if _, _, ok := keep.Kept(a, "PETR4"); ok {
		t.Error("the oldest stays past the bound")
	}
	if got, _, ok := keep.Kept(b, "PETR4"); !ok || got.Spot != 42 {
		t.Errorf("Kept(b) = %+v %v", got, ok)
	}
}
