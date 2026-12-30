package journal

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

var exportHeader = []string{
	"opened", "closed", "symbol", "side", "contracts", "entry", "stop", "target", "exit",
	"exit reason", "net", "r", "max favorable", "max adverse", "minutes", "score", "atr",
	"stop points", "advisor", "confidence", "advice reasons", "why",
}

// Export writes the trades as CSV, one row a trade and one column for every
// sign read at the entry, for a spreadsheet. Times are in loc.
func Export(w io.Writer, trades []trade.Trade, loc *time.Location) error {
	signs := signColumns(trades)
	header := append(append([]string(nil), exportHeader...), signs...)
	out := csv.NewWriter(w)
	if err := out.Write(header); err != nil {
		return err
	}
	for _, t := range trades {
		row := []string{
			t.OpenedAt.In(loc).Format(time.DateTime), t.ClosedAt.In(loc).Format(time.DateTime),
			t.Symbol, t.Plan.Side.String(), strconv.Itoa(t.Plan.Contracts),
			points(t.Plan.Entry), points(t.Plan.Stop), points(t.Plan.Target), points(t.Exit),
			string(t.ExitReason), reais(t.Net), strconv.FormatFloat(t.R(), 'f', 2, 64),
			points(t.MaxFavorable), points(t.MaxAdverse),
			strconv.FormatFloat(t.ClosedAt.Sub(t.OpenedAt).Minutes(), 'f', -1, 64),
		}
		votes := map[string]string{}
		if c := t.Context; c != nil {
			model, confidence, reasons := "", "", ""
			if c.Advice != nil {
				model, confidence, reasons = c.Advice.Model, strconv.Itoa(c.Advice.Confidence), c.Advice.Reasons
			}
			row = append(row, strconv.Itoa(c.Score), points(c.ATR), points(c.StopPoints), model, confidence, reasons, c.Why)
			for _, v := range c.Votes {
				votes[signName(v)] = v.Direction.String()
			}
		} else {
			row = append(row, "", "", "", "", "", "", "")
		}
		for _, s := range signs {
			row = append(row, votes[s])
		}
		for i := range row {
			row[i] = cell(row[i])
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// signColumns names every sign that some trade read, the longest frame first.
func signColumns(trades []trade.Trade) []string {
	seen := map[string]bool{}
	var names []string
	for _, f := range market.Frames {
		for _, t := range trades {
			if t.Context == nil {
				continue
			}
			for _, v := range t.Context.Votes {
				if n := signName(v); v.Frame == f && !seen[n] {
					seen[n] = true
					names = append(names, n)
				}
			}
		}
	}
	return names
}

func signName(v signal.Vote) string { return v.Frame.String() + " " + string(v.Check) }

func points(p market.Points) string { return strconv.FormatInt(int64(p), 10) }

// reais writes money with a dot, as spreadsheets read it in any locale's CSV
// import.
func reais(m risk.Money) string {
	c := int64(m)
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	return fmt.Sprintf("%s%d.%02d", sign, c/100, c%100)
}

// cell keeps outside text, such as the reasons of the advisor, from running
// as a formula when the file is opened in a spreadsheet.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		if _, err := strconv.ParseFloat(s, 64); err == nil {
			return s // a negative number
		}
		return "'" + s
	}
	return s
}

// ExportFile writes every trade of the mode to a new CSV file in the export
// folder of dir, readable only by its user, and returns its path.
func ExportFile(dir, mode string, loc *time.Location, now time.Time) (string, error) {
	j, err := Open(dir, mode)
	if err != nil {
		return "", err
	}
	trades, err := j.Trades(context.Background())
	if cerr := j.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	if len(trades) == 0 {
		return "", errors.New("no trades yet")
	}
	folder := filepath.Join(dir, "export")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", fmt.Errorf("export folder: %w", err)
	}
	path := filepath.Join(folder, fmt.Sprintf("trades-%s-%s.csv", mode, now.In(loc).Format("2006-01-02-1504")))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("export file: %w", err)
	}
	werr := Export(f, trades, loc)
	if err := errors.Join(werr, f.Close()); err != nil {
		return "", fmt.Errorf("export: %w", err)
	}
	return path, nil
}
