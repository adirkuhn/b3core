package recording

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
)

// BacktestRow is the result of one try of a backtest.
type BacktestRow struct {
	Try, Changes              string
	Trades, DaysUp            int
	WinRate, ProfitFactor     float64
	Net, MaxDrawdown          risk.Money
	PerDay, WorstDay, BestDay risk.Money
}

// BacktestRun is a backtest to keep: its report, the settings file it ran
// with and a row a try.
type BacktestRun struct {
	At       time.Time
	From, To string
	Days     int
	Report   []byte
	Settings []byte
	Rows     []BacktestRow
}

// summaryHeader names the columns of the summary of every run kept.
var summaryHeader = []string{"run", "from", "to", "days", "try", "changes", "trades", "win%", "net", "pf",
	"max drawdown", "days+", "per day", "worst day", "best day"}

// KeepBacktest writes the report and the settings of a run in a folder, and
// adds its rows to the summary there, a spreadsheet apart by semicolons with
// decimal commas. It returns the path of the report.
func KeepBacktest(dir string, r BacktestRun) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	stamp := r.At.Format("2006-01-02_150405")
	report := filepath.Join(dir, stamp+"-report.txt")
	if err := create(report, r.Report); err != nil {
		return "", err
	}
	if err := create(filepath.Join(dir, stamp+"-winbot.yaml"), r.Settings); err != nil {
		return "", err
	}
	summary := filepath.Join(dir, "summary.csv")
	_, err := os.Stat(summary)
	fresh := errors.Is(err, fs.ErrNotExist)
	f, err := os.OpenFile(summary, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Comma = ';'
	if fresh {
		_ = w.Write(summaryHeader)
	}
	for _, row := range r.Rows {
		_ = w.Write([]string{stamp, r.From, r.To, strconv.Itoa(r.Days), row.Try, row.Changes,
			strconv.Itoa(row.Trades), decimal(row.WinRate, 1), reais(row.Net), decimal(row.ProfitFactor, 2),
			reais(row.MaxDrawdown), strconv.Itoa(row.DaysUp), reais(row.PerDay), reais(row.WorstDay), reais(row.BestDay)})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return report, f.Close()
}

// create writes a new file, never one already there.
func create(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// reais is money with a decimal comma and no thousands, as a spreadsheet
// in Brazil reads it.
func reais(m risk.Money) string {
	sign := ""
	if m < 0 {
		sign, m = "-", -m
	}
	return fmt.Sprintf("%s%d,%02d", sign, int64(m)/100, int64(m)%100)
}

func decimal(v float64, places int) string {
	s := strconv.FormatFloat(v, 'f', places, 64)
	for i := range s {
		if s[i] == '.' {
			return s[:i] + "," + s[i+1:]
		}
	}
	return s
}
