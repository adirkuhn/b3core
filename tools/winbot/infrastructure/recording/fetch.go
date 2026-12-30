package recording

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// Past reads the bars and trades of past days.
type Past interface {
	RangeBars(ctx context.Context, symbol string, frame market.Timeframe, from, to time.Time) ([]market.Bar, error)
	RangeTrades(ctx context.Context, symbol string, from, to time.Time) ([]market.Tick, error)
}

// Day is a past session to fetch: its name YYYY-MM-DD, the contract traded
// on it, and when it opened and closed.
type Day struct {
	Date        string
	Symbol      string
	Open, Close time.Time
}

// FetchReport tells how the days were fetched: with their trades, built from
// their minute bars, already recorded, or with no data (a holiday).
type FetchReport struct {
	Trades, Synthetic, Kept, Empty int
}

// maxRangeTrades is how many trades the bridge answers at most: a range that
// reaches it is read again in halves. A session is read tradeWindow at a time.
const (
	maxRangeTrades = 150_000
	tradeWindow    = 5 * time.Minute
)

// historyFrames are the frames whose bars a replay begins with.
var historyFrames = []market.Timeframe{market.M1, market.M2, market.M5, market.M15, market.M30, market.H1}

// Fetch records the days that are not recorded yet, each in its folder as a
// recording of the day would be: the bars of each frame up to the open, and
// the trades of the session. A day whose trades the terminal no longer has
// gets four ticks a minute from its minute bars, open, high and low in the
// order they likely came, and close, and a file named synthetic.
func Fetch(ctx context.Context, past Past, root string, days []Day, bars int) (FetchReport, error) {
	var report FetchReport
	for _, d := range days {
		dir := filepath.Join(root, d.Date)
		if _, err := os.Stat(filepath.Join(dir, "ticks.csv")); err == nil {
			report.Kept++
			continue
		}
		ticks, err := trades(ctx, past, d.Symbol, d.Open, d.Close)
		if err != nil {
			return report, fmt.Errorf("trades of %s: %w", d.Date, err)
		}
		synthetic := false
		if len(ticks) == 0 {
			minutes, err := past.RangeBars(ctx, d.Symbol, market.M1, d.Open, d.Close)
			if err != nil {
				return report, fmt.Errorf("bars of %s: %w", d.Date, err)
			}
			ticks, synthetic = fromBars(minutes), true
		}
		if len(ticks) == 0 {
			report.Empty++
			continue
		}
		if err := write(ctx, past, dir, d, ticks, synthetic, bars); err != nil {
			return report, err
		}
		if synthetic {
			report.Synthetic++
		} else {
			report.Trades++
		}
	}
	return report, nil
}

// trades reads the trades of a session a window at a time, and a range that
// fills the answer in halves.
func trades(ctx context.Context, past Past, symbol string, from, to time.Time) ([]market.Tick, error) {
	var out []market.Tick
	for at := from; at.Before(to); at = at.Add(tradeWindow) {
		got, err := split(ctx, past, symbol, at, minTime(at.Add(tradeWindow), to))
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
	}
	return out, nil
}

func split(ctx context.Context, past Past, symbol string, from, to time.Time) ([]market.Tick, error) {
	got, err := past.RangeTrades(ctx, symbol, from, to)
	if err != nil || len(got) < maxRangeTrades || to.Sub(from) <= time.Second {
		return got, err
	}
	mid := from.Add(to.Sub(from) / 2)
	first, err := split(ctx, past, symbol, from, mid)
	if err != nil {
		return nil, err
	}
	second, err := split(ctx, past, symbol, mid, to)
	return append(first, second...), err
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// fromBars builds four ticks a minute from minute bars: the open, the low
// then the high of a bar that rose, or the high then the low of one that
// fell, and the close, the volume shared among them.
func fromBars(bars []market.Bar) []market.Tick {
	var out []market.Tick
	for _, b := range bars {
		first, second := b.Low, b.High
		if b.Close < b.Open {
			first, second = b.High, b.Low
		}
		v := max(b.Volume/4, 1)
		for i, p := range []market.Points{b.Open, first, second, b.Close} {
			out = append(out, market.Tick{At: b.Start.Add(time.Duration(i) * 15 * time.Second), Last: p, Bid: p - 5, Ask: p, Volume: v})
		}
	}
	return out
}

// write records a day in a new folder, which takes its name only once whole.
func write(ctx context.Context, past Past, dir string, d Day, ticks []market.Tick, synthetic bool, count int) error {
	tmp := dir + ".fetching"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return err
	}
	for _, frame := range historyFrames {
		// Nights and weekends lie between the bars: read far enough back.
		from := d.Open.Add(-max(3*time.Duration(count)*frame.Duration(), 10*24*time.Hour))
		bars, err := past.RangeBars(ctx, d.Symbol, frame, from, d.Open)
		if err != nil {
			return fmt.Errorf("bars %s of %s: %w", frame, d.Date, err)
		}
		bars = bars[max(0, len(bars)-count):]
		rows := make([][]string, 0, len(bars))
		for _, b := range bars {
			rows = append(rows, []string{i64(b.Start.Unix()), p(b.Open), p(b.High), p(b.Low), p(b.Close), i64(b.Volume)})
		}
		if err := writeCSV(filepath.Join(tmp, "history-"+frame.String()+".csv"), rows); err != nil {
			return err
		}
	}
	rows := make([][]string, 0, len(ticks))
	for _, t := range ticks {
		rows = append(rows, []string{i64(t.At.UnixMilli()), p(t.Last), p(t.Bid), p(t.Ask), i64(t.Volume)})
	}
	if err := writeCSV(filepath.Join(tmp, "ticks.csv"), rows); err != nil {
		return err
	}
	if synthetic {
		if err := os.WriteFile(filepath.Join(tmp, "synthetic"), []byte("ticks built from the minute bars\n"), 0o600); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, dir); err != nil {
		return errors.Join(fmt.Errorf("record %s: %w", d.Date, err), os.RemoveAll(tmp))
	}
	return nil
}

func writeCSV(path string, rows [][]string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	if err := w.WriteAll(rows); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
