package recording_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/recording"
)

var t0 = time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)

type source struct{ batches [][]market.Tick }

func (s *source) History(_ context.Context, _ string, frame market.Timeframe, _ int) ([]market.Bar, error) {
	return []market.Bar{{Start: t0.Add(-frame.Duration()), Frame: frame, Open: 1, High: 3, Low: 1, Close: 2, Volume: 9}}, nil
}

func (s *source) Ticks(context.Context, string) ([]market.Tick, error) {
	if len(s.batches) == 0 {
		return nil, nil
	}
	b := s.batches[0]
	s.batches = s.batches[1:]
	return b, nil
}

func TestRecordThenReplay(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	ticks := []market.Tick{
		{At: t0, Last: 130000, Bid: 129995, Ask: 130000, Volume: 1},
		{At: t0.Add(300 * time.Millisecond), Last: 130005, Bid: 130000, Ask: 130005, Volume: 2},
		{At: t0.Add(2 * time.Second), Last: 130010, Bid: 130005, Ask: 130010, Volume: 3},
	}
	rec, err := recording.NewRecorder(&source{batches: [][]market.Tick{ticks[:2], ticks[2:]}}, dir, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rec.History(ctx, "WING27", market.M5, 10); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := rec.Ticks(ctx, "WING27"); err != nil {
			t.Fatal(err)
		}
	}
	if err := rec.Close(); err != nil {
		t.Fatal(err)
	}

	replay, err := recording.OpenReplay(dir, "2026-12-29")
	if err != nil {
		t.Fatal(err)
	}
	bars, err := replay.History(ctx, "WING27", market.M5, 10)
	if err != nil || len(bars) != 1 || bars[0].Close != 2 || !bars[0].Start.Equal(t0.Add(-5*time.Minute)) {
		t.Fatalf("History() = %+v, %v", bars, err)
	}
	if missing, _ := replay.History(ctx, "WING27", market.H1, 10); len(missing) != 0 {
		t.Errorf("unrecorded frame = %v", missing)
	}
	first, _ := replay.Ticks(ctx, "WING27")
	if len(first) != 2 || first[1] != ticks[1] {
		t.Fatalf("first second = %+v", first)
	}
	if !replay.Now().Equal(ticks[1].At) {
		t.Errorf("Now() = %s, want the last tick", replay.Now())
	}
	second, _ := replay.Ticks(ctx, "WING27")
	if len(second) != 1 || second[0] != ticks[2] {
		t.Fatalf("second = %+v", second)
	}
	if _, err := replay.Ticks(ctx, "WING27"); !errors.Is(err, io.EOF) {
		t.Errorf("end error = %v, want EOF", err)
	}
}

func TestOpenReplayRefusesBadDays(t *testing.T) {
	if _, err := recording.OpenReplay(t.TempDir(), "../../etc"); err == nil {
		t.Error("a path was accepted as a day")
	}
	if _, err := recording.OpenReplay(t.TempDir(), "2026-12-29"); err == nil {
		t.Error("a missing day was accepted")
	}
}
