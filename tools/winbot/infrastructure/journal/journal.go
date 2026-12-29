// Package journal keeps the decisions and trades of the bot in JSON lines
// files, one trades file for each mode and one decisions file a day.
package journal

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

var modeName = regexp.MustCompile(`^[a-z]+$`)

// File is a journal on disk, readable only by its user.
type File struct {
	dir, mode string
	mu        sync.Mutex
	trades    *os.File
}

// Open the journal of a mode in a folder.
func Open(dir, mode string) (*File, error) {
	if !modeName.MatchString(mode) {
		return nil, fmt.Errorf("mode %q: letters only", mode)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("journal folder: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "trades-"+mode+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("trades file: %w", err)
	}
	return &File{dir: dir, mode: mode, trades: f}, nil
}

// Close the files.
func (j *File) Close() error { return j.trades.Close() }

// RecordTrade appends a closed trade.
func (j *File) RecordTrade(_ context.Context, t trade.Trade) error {
	line, err := json.Marshal(t)
	if err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, err := j.trades.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("write trade: %w", err)
	}
	return j.trades.Sync()
}

// RecordDecision appends a decision to the file of its day.
func (j *File) RecordDecision(_ context.Context, d application.Decision) error {
	line, err := json.Marshal(d)
	if err != nil {
		return err
	}
	name := fmt.Sprintf("decisions-%s-%s.jsonl", j.mode, d.At.In(brasilia).Format("2006-01-02"))
	j.mu.Lock()
	defer j.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(j.dir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("decisions file: %w", err)
	}
	_, werr := f.Write(append(line, '\n'))
	return errors.Join(werr, f.Close())
}

// Trades reads every closed trade of the mode.
func (j *File) Trades(context.Context) ([]trade.Trade, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	f, err := os.Open(filepath.Join(j.dir, "trades-"+j.mode+".jsonl"))
	if err != nil {
		return nil, fmt.Errorf("read trades: %w", err)
	}
	defer f.Close()
	var out []trade.Trade
	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 64*1024), 1<<20)
	for n := 1; scan.Scan(); n++ {
		if len(scan.Bytes()) == 0 {
			continue
		}
		var t trade.Trade
		if err := json.Unmarshal(scan.Bytes(), &t); err != nil {
			return nil, fmt.Errorf("trades line %d: %w", n, err)
		}
		out = append(out, t)
	}
	return out, scan.Err()
}

// Memory is a journal that lives as long as the program, for replays.
type Memory struct {
	mu        sync.Mutex
	trades    []trade.Trade
	decisions []application.Decision
}

// NewMemory builds an empty journal.
func NewMemory() *Memory { return &Memory{} }

// RecordTrade keeps a trade.
func (m *Memory) RecordTrade(_ context.Context, t trade.Trade) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.trades = append(m.trades, t)
	return nil
}

// RecordDecision keeps a decision.
func (m *Memory) RecordDecision(_ context.Context, d application.Decision) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.decisions = append(m.decisions, d)
	return nil
}

// Trades returns the trades kept.
func (m *Memory) Trades(context.Context) ([]trade.Trade, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]trade.Trade(nil), m.trades...), nil
}

// Decisions returns the decisions kept.
func (m *Memory) Decisions() []application.Decision {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]application.Decision(nil), m.decisions...)
}
