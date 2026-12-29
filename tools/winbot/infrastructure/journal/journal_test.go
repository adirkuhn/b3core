package journal_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/journal"
)

var at = time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)

func TestFileJournalKeepsTradesAcrossRuns(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	j, err := journal.Open(dir, "simulation")
	if err != nil {
		t.Fatal(err)
	}
	tr := trade.Trade{Position: trade.Position{ID: "sim-1", Symbol: "WING27", Plan: risk.Plan{Side: signal.Long, Entry: 130000, Stop: 129900, Target: 130300, Contracts: 2}, OpenedAt: at},
		ClosedAt: at.Add(time.Minute), Exit: 130300, ExitReason: trade.ExitTarget, Net: risk.Reais(119)}
	if err := j.RecordTrade(ctx, tr); err != nil {
		t.Fatal(err)
	}
	if err := j.RecordDecision(ctx, application.Decision{At: at, Outcome: application.OutcomeSkipped, Reason: "no"}); err != nil {
		t.Fatal(err)
	}
	j.Close()

	again, err := journal.Open(dir, "simulation")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	got, err := again.Trades(ctx)
	if err != nil || len(got) != 1 {
		t.Fatalf("Trades() = %v, %v", got, err)
	}
	if got[0].Net != tr.Net || got[0].Plan != tr.Plan || !got[0].ClosedAt.Equal(tr.ClosedAt) || got[0].ExitReason != trade.ExitTarget {
		t.Errorf("trade = %+v, want %+v", got[0], tr)
	}
	// Each mode keeps its own trades.
	live, _ := journal.Open(dir, "live")
	defer live.Close()
	if trades, _ := live.Trades(ctx); len(trades) != 0 {
		t.Errorf("live trades = %v", trades)
	}
	if _, err := os.Stat(filepath.Join(dir, "decisions-simulation-2026-12-29.jsonl")); err != nil {
		t.Errorf("no decisions file: %v", err)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(filepath.Join(dir, "trades-simulation.jsonl"))
		if info.Mode().Perm() != 0o600 {
			t.Errorf("trades file mode = %v, want 0600", info.Mode().Perm())
		}
	}
}

func TestBadModeIsRefused(t *testing.T) {
	if _, err := journal.Open(t.TempDir(), "../x"); err == nil {
		t.Error("Open() accepted a path in the mode")
	}
}

func TestMemoryJournal(t *testing.T) {
	m := journal.NewMemory()
	ctx := context.Background()
	_ = m.RecordTrade(ctx, trade.Trade{Net: 1})
	_ = m.RecordDecision(ctx, application.Decision{Outcome: application.OutcomeOpened})
	if trades, _ := m.Trades(ctx); len(trades) != 1 || len(m.Decisions()) != 1 {
		t.Errorf("memory = %v %v", trades, m.Decisions())
	}
}
