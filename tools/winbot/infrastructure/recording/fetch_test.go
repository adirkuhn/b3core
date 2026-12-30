package recording_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/recording"
)

// past answers the bars and trades of past days, with no trades on the days
// in bare.
type past struct {
	bare   map[string]bool
	ranges []time.Duration
	// back is how far before the open the bars of each frame were read.
	back map[market.Timeframe]time.Time
}

func (p *past) RangeBars(_ context.Context, _ string, frame market.Timeframe, from, to time.Time) ([]market.Bar, error) {
	if p.back == nil {
		p.back = map[market.Timeframe]time.Time{}
	}
	if _, ok := p.back[frame]; !ok && to.Hour() == 12 {
		p.back[frame] = from
	}
	var out []market.Bar
	for at := from.Truncate(frame.Duration()); at.Before(to); at = at.Add(frame.Duration()) {
		out = append(out, market.Bar{Start: at, Frame: frame, Open: 130000, High: 130050, Low: 129950, Close: 130020, Volume: 40})
	}
	return out, nil
}

func (p *past) RangeTrades(_ context.Context, _ string, from, to time.Time) ([]market.Tick, error) {
	p.ranges = append(p.ranges, to.Sub(from))
	if p.bare[from.Format(time.DateOnly)] {
		return nil, nil
	}
	return []market.Tick{{At: from.Add(time.Second), Last: 130000, Bid: 129995, Ask: 130000, Volume: 2}}, nil
}

func TestFetchRecordsEachPastDayOnceAndBuildsTicksFromBarsWhenThereAreNone(t *testing.T) {
	root := t.TempDir()
	open := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) // 09:00 in Brasília
	days := []recording.Day{
		{Date: "2026-12-01", Symbol: "WINZ26", Open: open, Close: open.Add(2 * time.Hour)},
		{Date: "2026-12-02", Symbol: "WINZ26", Open: open.Add(24 * time.Hour), Close: open.Add(26 * time.Hour)},
		{Date: "2026-12-03", Symbol: "WINZ26", Open: open.Add(48 * time.Hour), Close: open.Add(50 * time.Hour)},
	}
	_ = os.MkdirAll(filepath.Join(root, "2026-12-03"), 0o700)
	_ = os.WriteFile(filepath.Join(root, "2026-12-03", "ticks.csv"), []byte("1,1,1,1,1\n"), 0o600)
	src := &past{bare: map[string]bool{"2026-12-02": true}}
	report, err := recording.Fetch(context.Background(), src, root, days, 300)
	if err != nil {
		t.Fatal(err)
	}
	if report.Trades != 1 || report.Synthetic != 1 || report.Kept != 1 {
		t.Errorf("report = %+v", report)
	}
	// The nights and weekends hold no bars: the minute bars of the history
	// come from the days before.
	if back := open.Sub(src.back[market.M1]); back < 7*24*time.Hour {
		t.Errorf("minute bars read %v before the open", back)
	}
	for _, d := range src.ranges {
		if d > 5*time.Minute {
			t.Errorf("a read of trades covers %v", d)
		}
	}
	replay, err := recording.OpenReplay(root, "2026-12-01")
	if err != nil {
		t.Fatal(err)
	}
	bars, _ := replay.History(context.Background(), "WINZ26", market.M5, 300)
	if len(bars) == 0 || !bars[len(bars)-1].End().Equal(open) {
		t.Errorf("history of 5m ends %v, want the open", bars)
	}
	ticks, _ := replay.Ticks(context.Background(), "WINZ26")
	if len(ticks) != 1 || ticks[0].Volume != 2 {
		t.Errorf("first ticks = %+v", ticks)
	}
	// From the minute bars: open, the extremes and the close of each minute.
	raw, _ := os.ReadFile(filepath.Join(root, "2026-12-02", "ticks.csv"))
	if lines := strings.Count(string(raw), "\n"); lines != 4*120 {
		t.Errorf("synthetic ticks = %d, want 4 a minute", lines)
	}
	if _, err := os.Stat(filepath.Join(root, "2026-12-02", "synthetic")); err != nil {
		t.Error("the synthetic day is not marked")
	}
	if kept, _ := os.ReadFile(filepath.Join(root, "2026-12-03", "ticks.csv")); string(kept) != "1,1,1,1,1\n" {
		t.Error("a recorded day was fetched again")
	}
}
