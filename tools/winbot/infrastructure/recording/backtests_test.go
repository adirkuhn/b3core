package recording_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/recording"
)

// A summary kept before the columns of trades a month and contracts gets
// them in its header, its old rows left as they were.
func TestASummaryOfBeforeGetsTheNewColumns(t *testing.T) {
	dir := t.TempDir()
	old := "run;from;to;days;try;changes;trades;win%;net;pf;max drawdown;days+;per day;worst day;best day\n" +
		"2026-12-30_205631;2026-07-01;2026-12-29;124;current;;344;28,8;2609,00;1,16;1547,50;62;21,04;-243,50;610,50\n"
	_ = os.WriteFile(filepath.Join(dir, "summary.csv"), []byte(old), 0o600)
	_, err := recording.KeepBacktest(dir, recording.BacktestRun{At: time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC), From: "2026-07-01", To: "2026-07-31", Days: 21,
		Rows: []recording.BacktestRow{{Try: "current", Trades: 42, TradesPerMonth: 42, Contracts: 1.5}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "summary.csv"))
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 || !strings.HasSuffix(lines[0], ";best day;trades/month;contracts") ||
		!strings.HasSuffix(lines[1], ";610,50") || !strings.HasSuffix(lines[2], ";42,0;1,50") {
		t.Errorf("summary =\n%s", raw)
	}
}
