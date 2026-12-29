package journal_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/advice"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/journal"
)

func withContext() trade.Trade {
	p := trade.Position{ID: "1", Symbol: "WING27", OpenedAt: at, MaxFavorable: 120, MaxAdverse: 40,
		Plan: risk.Plan{Side: signal.Long, Entry: 130000, Stop: 129900, Target: 130300, Contracts: 2, Risk: risk.Reais(40)},
		Context: &trade.Context{Why: "long: all signs agree", Score: 100, ATR: 70, StopPoints: 100,
			Votes: []signal.Vote{
				{Frame: market.H1, Check: signal.Trend, Direction: signal.Long, Detail: "EMA 9 > 21"},
				{Frame: market.M1, Check: signal.Volume, Direction: signal.Long},
			},
			Advice: &advice.Advice{Direction: signal.Long, Confidence: 86, Reasons: "=HYPERLINK(\"x\") trend up", Model: "claude-opus-5-6"}}}
	return p.Close(at.Add(12*time.Minute), 129900, trade.ExitStop, risk.Cents(25))
}

func TestContextSurvivesTheFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	j, err := journal.Open(dir, "simulation")
	if err != nil {
		t.Fatal(err)
	}
	if err := j.RecordTrade(ctx, withContext()); err != nil {
		t.Fatal(err)
	}
	j.Close()
	again, _ := journal.Open(dir, "simulation")
	defer again.Close()
	got, _ := again.Trades(ctx)
	if len(got) != 1 || got[0].Context == nil || len(got[0].Context.Votes) != 2 || got[0].Context.Advice.Confidence != 86 || got[0].MaxFavorable != 120 {
		t.Fatalf("trades = %+v", got)
	}
	if got[0].Context.Votes[0].Frame != market.H1 || got[0].Context.Votes[0].Direction != signal.Long {
		t.Errorf("vote = %+v", got[0].Context.Votes[0])
	}
}

func TestExportCSV(t *testing.T) {
	var b bytes.Buffer
	if err := journal.Export(&b, []trade.Trade{withContext()}, time.FixedZone("BRT", -3*3600)); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&b).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %v, %v", rows, err)
	}
	col := map[string]string{}
	for i, h := range rows[0] {
		col[h] = rows[1][i]
	}
	want := map[string]string{
		"opened": "2026-12-29 11:00:00", "side": "long", "exit reason": "stop", "max favorable": "120",
		"max adverse": "40", "minutes": "12", "confidence": "86", "60m trend": "long", "1m volume": "long",
		"why": "long: all signs agree",
	}
	for k, v := range want {
		if col[k] != v {
			t.Errorf("%s = %q, want %q", k, col[k], v)
		}
	}
	if r := col["r"]; !strings.HasPrefix(r, "-1.") {
		t.Errorf("r = %q", r)
	}
	// Text from the advisor must not run as a formula in a spreadsheet.
	if reasons := col["advice reasons"]; !strings.HasPrefix(reasons, "'=") {
		t.Errorf("advice reasons = %q, want it quoted", reasons)
	}
}

func TestExportFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if _, err := journal.ExportFile(dir, "simulation", time.UTC, at); err == nil {
		t.Error("exported with no trades")
	}
	j, _ := journal.Open(dir, "simulation")
	_ = j.RecordTrade(ctx, withContext())
	j.Close()
	path, err := journal.ExportFile(dir, "simulation", time.UTC, at)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "trades-simulation-2026-12-29-1400.csv" || filepath.Dir(path) != filepath.Join(dir, "export") {
		t.Errorf("path = %s", path)
	}
	data, _ := os.ReadFile(path)
	if strings.Count(string(data), "\n") != 2 {
		t.Errorf("file:\n%s", data)
	}
	if _, err := journal.ExportFile(dir, "../x", time.UTC, at); err == nil {
		t.Error("exported a bad mode")
	}
}
