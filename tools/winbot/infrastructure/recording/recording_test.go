package recording_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/recording"
)

var t0 = time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)

type source struct {
	batches [][]market.Tick
	close   market.Points
}

func (s *source) History(_ context.Context, _ string, frame market.Timeframe, _ int) ([]market.Bar, error) {
	return []market.Bar{{Start: t0.Add(-frame.Duration()), Frame: frame, Open: 1, High: 3, Low: 1, Close: max(s.close, 2), Volume: 9}}, nil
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

// A restart reads the backlog of ticks again: the recording keeps each tick
// once, and the bars of the first start of the day, which the replay begins
// with.
func TestARestartRecordsNoTickTwiceAndKeepsTheFirstHistory(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	tick := func(after time.Duration, v int64) market.Tick {
		return market.Tick{At: t0.Add(after), Last: 130000, Bid: 129995, Ask: 130000, Volume: v}
	}
	first := []market.Tick{tick(0, 1), tick(time.Second, 2), tick(time.Second, 3)}
	rec, _ := recording.NewRecorder(&source{batches: [][]market.Tick{first}}, dir, t0)
	_, _ = rec.History(ctx, "WING27", market.M5, 10)
	_, _ = rec.Ticks(ctx, "WING27")
	_ = rec.Close()

	// The restart reads the backlog, a tick new at the same millisecond and
	// one later; its history ends later.
	again := []market.Tick{tick(0, 1), tick(time.Second, 2), tick(time.Second, 3), tick(time.Second, 4), tick(2*time.Second, 5)}
	later := &source{batches: [][]market.Tick{again}, close: 7}
	rec, _ = recording.NewRecorder(later, dir, t0.Add(time.Hour))
	_, _ = rec.History(ctx, "WING27", market.M5, 10)
	got, _ := rec.Ticks(ctx, "WING27")
	if len(got) != len(again) {
		t.Errorf("the engine gets %d ticks, want every one", len(got))
	}
	_ = rec.Close()

	replay, err := recording.OpenReplay(dir, "2026-12-29")
	if err != nil {
		t.Fatal(err)
	}
	var volumes []int64
	for {
		ticks, err := replay.Ticks(ctx, "WING27")
		if err != nil {
			break
		}
		for _, x := range ticks {
			volumes = append(volumes, x.Volume)
		}
	}
	if fmt.Sprint(volumes) != "[1 2 3 4 5]" {
		t.Errorf("replayed volumes = %v, want each tick once", volumes)
	}
	if bars, _ := replay.History(ctx, "WING27", market.M5, 10); len(bars) != 1 || bars[0].Close != 2 {
		t.Errorf("history = %+v, want that of the first start", bars)
	}
}

// A recording made before the fix went back in time at each restart: the
// replay drops the ticks older than one it played.
func TestTheReplaySkipsTicksThatGoBackInTime(t *testing.T) {
	dir := t.TempDir()
	day := filepath.Join(dir, "2026-12-29")
	_ = os.MkdirAll(day, 0o700)
	ms := t0.UnixMilli()
	rows := fmt.Sprintf("%d,1,1,1,1\n%d,1,1,1,2\n%d,1,1,1,1\n%d,1,1,1,2\n%d,1,1,1,3\n", ms, ms+1000, ms, ms+1000, ms+2000)
	_ = os.WriteFile(filepath.Join(day, "ticks.csv"), []byte(rows), 0o600)
	replay, err := recording.OpenReplay(dir, "2026-12-29")
	if err != nil {
		t.Fatal(err)
	}
	var volumes []int64
	for {
		ticks, err := replay.Ticks(context.Background(), "WING27")
		if err != nil {
			break
		}
		for _, x := range ticks {
			volumes = append(volumes, x.Volume)
		}
	}
	if fmt.Sprint(volumes) != "[1 2 3]" {
		t.Errorf("replayed volumes = %v", volumes)
	}
}

// A recording of before kept the history of its last start, which ends after
// the first tick: the replay takes only the bars closed before it.
func TestTheReplayHistoryEndsBeforeTheFirstTick(t *testing.T) {
	dir := t.TempDir()
	day := filepath.Join(dir, "2026-12-29")
	_ = os.MkdirAll(day, 0o700)
	_ = os.WriteFile(filepath.Join(day, "ticks.csv"), []byte(fmt.Sprintf("%d,1,1,1,1\n", t0.UnixMilli())), 0o600)
	history := ""
	for i := -3; i < 3; i++ {
		history += fmt.Sprintf("%d,1,1,1,%d,1\n", t0.Add(time.Duration(i)*5*time.Minute).Unix(), 10+i)
	}
	_ = os.WriteFile(filepath.Join(day, "history-5m.csv"), []byte(history), 0o600)
	replay, err := recording.OpenReplay(dir, "2026-12-29")
	if err != nil {
		t.Fatal(err)
	}
	bars, _ := replay.History(context.Background(), "WING27", market.M5, 10)
	if len(bars) != 3 || bars[2].Close != 9 {
		t.Errorf("history = %+v, want the three bars closed before the first tick", bars)
	}
}

func TestAReplayPlaysAgainFromTheStartWithoutReadingTheDayAgain(t *testing.T) {
	dir := t.TempDir()
	day := filepath.Join(dir, "2026-12-29")
	_ = os.MkdirAll(day, 0o700)
	_ = os.WriteFile(filepath.Join(day, "ticks.csv"), []byte(fmt.Sprintf("%d,1,1,1,1\n%d,2,2,2,2\n", t0.UnixMilli(), t0.Add(2*time.Second).UnixMilli())), 0o600)
	_ = os.WriteFile(filepath.Join(day, "history-5m.csv"), []byte(fmt.Sprintf("%d,1,1,1,9,1\n", t0.Add(-5*time.Minute).Unix())), 0o600)
	first, err := recording.OpenReplay(dir, "2026-12-29")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for {
		if _, err := first.Ticks(ctx, "WING27"); err != nil {
			break
		}
	}
	bars, _ := first.History(ctx, "WING27", market.M5, 10)
	bars[0].Close = 0 // a reader that changes what it got
	_ = os.RemoveAll(day)

	again := first.Again()
	if !again.Now().Equal(t0) {
		t.Errorf("again starts at %v", again.Now())
	}
	if ticks, err := again.Ticks(ctx, "WING27"); err != nil || len(ticks) != 1 || ticks[0].Volume != 1 {
		t.Errorf("first ticks again = %+v, %v", ticks, err)
	}
	if bars, _ := again.History(ctx, "WING27", market.M5, 10); len(bars) != 1 || bars[0].Close != 9 {
		t.Errorf("history again = %+v", bars)
	}
}

// The ticks of a day are kept read in ticks.bin beside the recording: the
// next replay reads them from there while the recording is the same, and
// reads the recording again once it changed or the file kept is broken.
func TestTheTicksReadAreKeptBesideTheRecording(t *testing.T) {
	dir := t.TempDir()
	day := filepath.Join(dir, "2026-12-29")
	_ = os.MkdirAll(day, 0o700)
	csvPath := filepath.Join(day, "ticks.csv")
	rows := fmt.Sprintf("%d,168000,167995,168005,3\n%d,168010,168005,168010,1\n%d,167990,167985,167995,12\n",
		t0.UnixMilli(), t0.Add(1500*time.Millisecond).UnixMilli(), t0.Add(2*time.Second).UnixMilli())
	_ = os.WriteFile(csvPath, []byte(rows), 0o600)
	ticksOf := func() []market.Tick {
		t.Helper()
		r, err := recording.OpenReplay(dir, "2026-12-29")
		if err != nil {
			t.Fatal(err)
		}
		var all []market.Tick
		for {
			batch, err := r.Ticks(context.Background(), "WING27")
			if err != nil {
				return all
			}
			all = append(all, batch...)
		}
	}
	fresh := ticksOf()
	if len(fresh) != 3 {
		t.Fatalf("ticks = %+v", fresh)
	}
	if _, err := os.Stat(filepath.Join(day, "ticks.bin")); err != nil {
		t.Fatalf("no ticks kept: %v", err)
	}
	// The same recording is read from the ticks kept, not again.
	info, _ := os.Stat(csvPath)
	_ = os.WriteFile(csvPath, []byte(strings.Repeat("x", int(info.Size()))), 0o600)
	_ = os.Chtimes(csvPath, info.ModTime(), info.ModTime())
	if got := ticksOf(); !reflect.DeepEqual(got, fresh) {
		t.Errorf("kept = %+v, want %+v", got, fresh)
	}
	// A recording that changed is read again.
	_ = os.WriteFile(csvPath, []byte(rows+fmt.Sprintf("%d,168020,168015,168020,2\n", t0.Add(3*time.Second).UnixMilli())), 0o600)
	if got := ticksOf(); len(got) != 4 || got[3].Last != 168020 {
		t.Errorf("changed = %+v", got)
	}
	// A broken file kept is read past.
	_ = os.WriteFile(filepath.Join(day, "ticks.bin"), []byte("WBTICKS1 broken"), 0o600)
	if got := ticksOf(); len(got) != 4 {
		t.Errorf("past a broken file = %+v", got)
	}
}

// A recording of before has no 2-minute bars: they are built from the
// session before, recorded beside it, in the prices of the contract of the
// day, which the minute bars of its history tell.
func TestTheTwoMinuteHistoryIsBuiltFromTheSessionBefore(t *testing.T) {
	dir := t.TempDir()
	before, day := filepath.Join(dir, "2026-12-28"), filepath.Join(dir, "2026-12-29")
	_ = os.MkdirAll(before, 0o700)
	_ = os.MkdirAll(day, 0o700)
	open := t0.Add(-26 * time.Hour) // 09:00 of the day before, in Brasília
	ticks, history := "", ""
	for i := range 9 * 60 {
		at := open.Add(time.Duration(i) * time.Minute)
		ticks += fmt.Sprintf("%d,%d,1,1,1\n", at.UnixMilli(), 1000+i)
		if i >= 9*60-300 {
			// The contract of the day trades 2000 points over the old one.
			history += fmt.Sprintf("%d,%d,%d,%d,%d,1\n", at.Unix(), 3000+i, 3000+i, 3000+i, 3000+i)
		}
	}
	_ = os.WriteFile(filepath.Join(before, "ticks.csv"), []byte(ticks), 0o600)
	_ = os.WriteFile(filepath.Join(day, "ticks.csv"), []byte(fmt.Sprintf("%d,1,1,1,1\n", t0.UnixMilli())), 0o600)
	_ = os.WriteFile(filepath.Join(day, "history-1m.csv"), []byte(history), 0o600)

	replay, err := recording.OpenReplay(dir, "2026-12-29")
	if err != nil {
		t.Fatal(err)
	}
	bars, _ := replay.History(context.Background(), "WING27", market.M2, 300)
	if len(bars) != 9*60/2 {
		t.Fatalf("%d bars, want the %d of the session before", len(bars), 9*60/2)
	}
	for i, b := range bars {
		if b.Frame != market.M2 || !b.Start.Equal(open.Add(time.Duration(2*i)*time.Minute)) || b.Close != market.Points(3000+2*i+1) {
			t.Fatalf("bar %d = %+v, want its close in the prices of the day", i, b)
		}
	}
}

func TestTheTwoMinuteHistoryRecordedIsKept(t *testing.T) {
	dir := t.TempDir()
	day := filepath.Join(dir, "2026-12-29")
	_ = os.MkdirAll(day, 0o700)
	_ = os.WriteFile(filepath.Join(day, "ticks.csv"), []byte(fmt.Sprintf("%d,1,1,1,1\n", t0.UnixMilli())), 0o600)
	_ = os.WriteFile(filepath.Join(day, "history-2m.csv"), []byte(fmt.Sprintf("%d,1,9,1,7,1\n", t0.Add(-2*time.Minute).Unix())), 0o600)
	replay, err := recording.OpenReplay(dir, "2026-12-29")
	if err != nil {
		t.Fatal(err)
	}
	if bars, _ := replay.History(context.Background(), "WING27", market.M2, 10); len(bars) != 1 || bars[0].Close != 7 {
		t.Errorf("history = %+v, want the recorded bar", bars)
	}
}
