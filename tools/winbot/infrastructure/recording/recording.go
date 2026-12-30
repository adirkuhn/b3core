// Package recording keeps the bars and ticks of each session on disk and
// plays them back, so that a day can be traded again by the same engine.
//
// A day is a folder named YYYY-MM-DD with history-<frame>.csv, whose lines
// are start (unix seconds), open, high, low, close, volume, and ticks.csv,
// whose lines are time (unix milliseconds), last, bid, ask, volume.
package recording

import (
	"bufio"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

var brasilia = time.FixedZone("BRT", -3*3600)

// Recorder passes a feed through and writes what it reads.
type Recorder struct {
	feed application.Feed
	dir  string
	mu   sync.Mutex
	file *os.File
	w    *bufio.Writer
	// last is the time of the last tick recorded, in milliseconds, and
	// again how many ticks of that millisecond a restart reads once more.
	last  int64
	again int
}

// tail is how much of the end of a recording a restart reads to find its
// last tick.
const tail = 1 << 20

// NewRecorder records into the folder of the day of now.
func NewRecorder(feed application.Feed, root string, now time.Time) (*Recorder, error) {
	dir := filepath.Join(root, now.In(brasilia).Format(time.DateOnly))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("recording folder: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "ticks.csv"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("ticks file: %w", err)
	}
	r := &Recorder{feed: feed, dir: dir, file: f, w: bufio.NewWriter(f)}
	r.last, r.again = lastTicks(filepath.Join(dir, "ticks.csv"))
	return r, nil
}

// lastTicks reads the time of the last tick of a recording and how many
// ticks it has of that millisecond.
func lastTicks(path string) (int64, int) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return 0, 0
	}
	from := max(0, info.Size()-tail)
	buf := make([]byte, info.Size()-from)
	if _, err := f.ReadAt(buf, from); err != nil && !errors.Is(err, io.EOF) {
		return 0, 0
	}
	lines := strings.Split(strings.TrimRight(string(buf), "\n"), "\n")
	if from > 0 {
		lines = lines[1:] // the first may be cut
	}
	var last int64
	count := 0
	for _, line := range lines {
		ms, err := strconv.ParseInt(strings.SplitN(line, ",", 2)[0], 10, 64)
		switch {
		case err != nil:
		case ms > last:
			last, count = ms, 1
		case ms == last:
			count++
		}
	}
	return last, count
}

// Close flushes the ticks.
func (r *Recorder) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return errors.Join(r.w.Flush(), r.file.Close())
}

// History reads and records the bars of a frame.
func (r *Recorder) History(ctx context.Context, symbol string, frame market.Timeframe, count int) ([]market.Bar, error) {
	bars, err := r.feed.History(ctx, symbol, frame, count)
	if err != nil {
		return nil, err
	}
	// The bars of the first start of the day stay: a replay begins with them.
	f, err := os.OpenFile(filepath.Join(r.dir, "history-"+frame.String()+".csv"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return bars, nil // already recorded today; a failed recording never stops the trading
	}
	w := csv.NewWriter(f)
	for _, b := range bars {
		_ = w.Write([]string{i64(b.Start.Unix()), p(b.Open), p(b.High), p(b.Low), p(b.Close), i64(b.Volume)})
	}
	w.Flush()
	_ = f.Close()
	return bars, nil
}

// Ticks reads and records the new ticks.
func (r *Recorder) Ticks(ctx context.Context, symbol string) ([]market.Tick, error) {
	ticks, err := r.feed.Ticks(ctx, symbol)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	w := csv.NewWriter(r.w)
	for _, t := range ticks {
		// A restart reads its backlog again: those ticks are recorded already.
		switch ms := t.At.UnixMilli(); {
		case ms < r.last:
			continue
		case ms == r.last && r.again > 0:
			r.again--
			continue
		case ms > r.last:
			r.last, r.again = ms, 0
		}
		_ = w.Write([]string{i64(t.At.UnixMilli()), p(t.Last), p(t.Bid), p(t.Ask), i64(t.Volume)})
	}
	w.Flush()
	_ = r.w.Flush()
	return ticks, nil
}

func i64(n int64) string       { return strconv.FormatInt(n, 10) }
func p(n market.Points) string { return strconv.FormatInt(int64(n), 10) }

// Replay plays a recorded day back, one second of ticks at a time. Its clock
// is the time of the last tick played.
type Replay struct {
	ticks   []market.Tick
	history map[market.Timeframe][]market.Bar
	next    int
	now     time.Time
}

// OpenReplay reads the recorded day YYYY-MM-DD in a folder.
func OpenReplay(root, day string) (*Replay, error) {
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return nil, fmt.Errorf("day %q: use YYYY-MM-DD", day)
	}
	dir := filepath.Join(root, day)
	r := &Replay{history: map[market.Timeframe][]market.Bar{}}
	csvPath, binPath := filepath.Join(dir, "ticks.csv"), filepath.Join(dir, "ticks.bin")
	info, err := os.Stat(csvPath)
	if err != nil {
		return nil, fmt.Errorf("no recording of %s: %w", day, err)
	}
	if kept, ok := readTicksBin(binPath, info); ok {
		r.ticks = kept
	} else {
		if r.ticks, err = readTicksCSV(csvPath, info.Size()); err != nil {
			return nil, fmt.Errorf("ticks of %s: %w", day, err)
		}
		// Kept read for the next replay; a folder that cannot keep it only
		// reads the recording again.
		_ = writeTicksBin(binPath, info, r.ticks)
	}
	if len(r.ticks) > 0 {
		r.now = r.ticks[0].At
	}
	for _, frame := range historyFrames {
		bars, err := readHistory(dir, frame, r.ticks)
		if err != nil {
			return nil, err
		}
		r.history[frame] = bars
	}
	return r, nil
}

// readTicksCSV reads the ticks of a recording.
func readTicksCSV(path string, size int64) ([]market.Tick, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// A line of ticks is some 40 bytes: room for all of them at once.
	ticks := make([]market.Tick, 0, size/36)
	var newest int64
	again := false
	err = rows(f, 5, func(line int, n []int64) error {
		// A recording of before kept the backlog of each restart again: from
		// a tick back in time, those up to the newest played are skipped.
		again = n[0] < newest || again && n[0] == newest
		if again {
			return nil
		}
		newest = n[0]
		ticks = append(ticks, market.Tick{At: time.UnixMilli(n[0]).UTC(), Last: market.Points(n[1]), Bid: market.Points(n[2]), Ask: market.Points(n[3]), Volume: n[4]})
		return nil
	})
	return ticks, err
}

// Again is the same day played again from its start, without reading it
// again: the ticks are shared, and never changed by the reader.
func (r *Replay) Again() *Replay {
	out := &Replay{ticks: r.ticks, history: r.history}
	if len(r.ticks) > 0 {
		out.now = r.ticks[0].At
	}
	return out
}

// rows reads lines of n whole numbers apart by commas.
func rows(f io.Reader, n int, each func(line int, values []int64) error) error {
	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 64*1024), 1<<20)
	values := make([]int64, n)
	for line := 1; scan.Scan(); line++ {
		text := scan.Text()
		for i := range n {
			field := text
			if k := strings.IndexByte(text, ','); k >= 0 {
				field, text = text[:k], text[k+1:]
			} else if i < n-1 {
				return fmt.Errorf("line %d: want %d fields", line, n)
			} else {
				text = ""
			}
			v, err := strconv.ParseInt(field, 10, 64)
			if err != nil {
				return fmt.Errorf("line %d: %w", line, err)
			}
			values[i] = v
		}
		if text != "" {
			return fmt.Errorf("line %d: want %d fields", line, n)
		}
		if err := each(line, values); err != nil {
			return err
		}
	}
	return scan.Err()
}

// readHistory reads the recorded bars of a frame, none when it was not
// recorded. A recording of before kept the history of its last start: only
// the bars closed by the first tick are history.
func readHistory(dir string, frame market.Timeframe, ticks []market.Tick) ([]market.Bar, error) {
	f, err := os.Open(filepath.Join(dir, "history-"+frame.String()+".csv"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var bars []market.Bar
	err = rows(f, 6, func(_ int, n []int64) error {
		b := market.Bar{Start: time.Unix(n[0], 0).UTC(), Frame: frame, Open: market.Points(n[1]), High: market.Points(n[2]), Low: market.Points(n[3]), Close: market.Points(n[4]), Volume: n[5]}
		if len(ticks) == 0 || !b.End().After(ticks[0].At) {
			bars = append(bars, b)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("history %s: %w", frame, err)
	}
	return bars, nil
}

// History is a copy of the recorded bars of a frame.
func (r *Replay) History(_ context.Context, _ string, frame market.Timeframe, count int) ([]market.Bar, error) {
	bars := r.history[frame]
	return append([]market.Bar(nil), bars[max(0, len(bars)-count):]...), nil
}

// Ticks plays the ticks of the next second, then io.EOF at the end.
func (r *Replay) Ticks(context.Context, string) ([]market.Tick, error) {
	if r.next >= len(r.ticks) {
		return nil, io.EOF
	}
	second := r.ticks[r.next].At.Truncate(time.Second)
	start := r.next
	for r.next < len(r.ticks) && r.ticks[r.next].At.Truncate(time.Second).Equal(second) {
		r.next++
	}
	batch := r.ticks[start:r.next:r.next]
	r.now = batch[len(batch)-1].At
	return batch, nil
}

// Now is the time of the last tick played.
func (r *Replay) Now() time.Time { return r.now }
