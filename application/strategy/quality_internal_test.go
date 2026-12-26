package strategy

import (
	"testing"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/fundamentals"
)

// TestASessionExpectsTheResultsKnownOnIt: the backtest of a past session
// estimates the next results from what was public on it.
func TestASessionExpectsTheResultsKnownOnIt(t *testing.T) {
	c := company{releases: []fundamentals.Release{
		{CNPJ: "x", PeriodEnd: calendar.Date(2025, 6, 30), Received: calendar.Date(2025, 8, 6)},
		{CNPJ: "x", PeriodEnd: calendar.Date(2025, 9, 30), Received: calendar.Date(2025, 11, 5)},
		{CNPJ: "x", PeriodEnd: calendar.Date(2026, 6, 30), Received: calendar.Date(2026, 8, 5)},
		{CNPJ: "x", PeriodEnd: calendar.Date(2026, 9, 30), Received: calendar.Date(2026, 11, 4)},
	}}
	if got := c.releaseAfter(calendar.Date(2026, 9, 1)); got == nil || !got.Equal(calendar.Date(2026, 11, 5)) {
		t.Errorf("on 2026-09-01: %v, want 2026-11-05", got)
	}
	if got := c.releaseAfter(calendar.Date(2026, 12, 1)); got != nil {
		t.Errorf("without the year before: %v", got)
	}
	if got := (company{}).releaseAfter(calendar.Date(2026, 9, 1)); got != nil {
		t.Errorf("unknown company: %v", got)
	}
}
