package b3_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/infrastructure/b3"
)

// yearFile is an annual file with the rows of each day, in the order given.
func yearFile(trailerCount int, days ...string) []byte {
	lines := []string{fmt.Sprintf("%-245s", "00COTAHIST.2026BOVESPA 20261231")}
	records := 0
	for _, day := range days {
		for _, r := range []row{sample[0], sample[7]} {
			lines = append(lines, strings.Replace(r.String(), "0120261218", "01"+day, 1))
			records++
		}
	}
	if trailerCount < 0 {
		trailerCount = records
	}
	lines = append(lines, fmt.Sprintf("%-245s", fmt.Sprintf("99COTAHIST.2026BOVESPA 20261231%011d", trailerCount)))
	return []byte(strings.Join(lines, "\r\n") + "\r\n")
}

// passes reads the same bytes on each pass.
func passes(data []byte) func(func(io.Reader) error) error {
	return func(read func(io.Reader) error) error { return read(bytes.NewReader(data)) }
}

// TestParseYearGathersEachSession: the annual files of B3 are not ordered by
// date, and the records of a day come in several blocks.
func TestParseYearGathersEachSession(t *testing.T) {
	var dates []string
	var options []int
	err := b3.ParseYear(passes(yearFile(-1, "20260302", "20260105", "20260302", "20260105", "20260106")), 2026, func(day market.Day) error {
		dates = append(dates, day.Date.Format(time.DateOnly))
		options = append(options, len(day.Options))
		return nil
	})
	if err != nil || strings.Join(dates, " ") != "2026-01-05 2026-01-06 2026-03-02" || fmt.Sprint(options) != "[2 1 2]" {
		t.Errorf("ParseYear() = %v, days %v, options %v", err, dates, options)
	}
}

func TestParseYearPassesEachSession(t *testing.T) {
	var dates []string
	err := b3.ParseYear(passes(yearFile(-1, "20261217", "20261218", "20261221")), 2026, func(day market.Day) error {
		dates = append(dates, day.Date.Format(time.DateOnly))
		if len(day.Assets) != 1 || len(day.Options) != 1 || !day.Options[0].Date.Equal(day.Date) || !day.Assets[0].Date.Equal(day.Date) {
			t.Errorf("day %+v", day)
		}
		return nil
	})
	if err != nil || strings.Join(dates, " ") != "2026-12-17 2026-12-18 2026-12-21" {
		t.Errorf("ParseYear() = %v, days %v", err, dates)
	}
}

// Until 1998 B3 named assets in another form, such as "PET 2", which today's
// tickers do not continue, and some index options of 1999 have no strike.
// An annual file leaves those records out instead of failing.
func TestParseYearLeavesOutRecordsOfTheOldForm(t *testing.T) {
	old := strings.Replace(string(yearFile(-1, "19980102")), "ABCD4       ", "PET 2       ", 1)
	old = strings.Replace(old, "0000000004000", "0000000000000", 1) // the option has no strike
	days := 0
	err := b3.ParseYear(passes([]byte(old)), 1998, func(day market.Day) error {
		days++
		if len(day.Assets) != 0 || len(day.Options) != 0 {
			t.Errorf("kept %+v", day)
		}
		return nil
	})
	if err != nil || days != 1 {
		t.Errorf("ParseYear() = %v after %d days", err, days)
	}
	if _, err := b3.Parse(strings.NewReader(strings.ReplaceAll(old, "0119980102", "0120261218"))); err == nil {
		t.Error("a daily file with the old form was accepted")
	}
}

func TestParseYearRejectsDamagedFiles(t *testing.T) {
	for name, data := range map[string][]byte{
		"other year":   yearFile(-1, "20261217", "20251230"),
		"short record": bytes.Replace(yearFile(-1, "20260105", "20261217"), []byte("ABCD4       "), []byte("ABCD4"), 2),
		"wrong count":  yearFile(5, "20261217", "20261218"),
		"no records":   yearFile(-1),
		"no trailer":   yearFile(-1, "20261217")[:247*3],
	} {
		// Nothing is passed on before the whole file was checked.
		calls := 0
		if err := b3.ParseYear(passes(data), 2026, func(market.Day) error { calls++; return nil }); err == nil || calls > 0 {
			t.Errorf("%s: accepted, %d days passed on", name, calls)
		}
	}
	stop := errors.New("stop")
	calls := 0
	err := b3.ParseYear(passes(yearFile(-1, "20261217", "20261218")), 2026, func(market.Day) error { calls++; return stop })
	if !errors.Is(err, stop) || calls != 1 {
		t.Errorf("error of the caller: %v after %d calls", err, calls)
	}
}

func TestYear(t *testing.T) {
	const path = "/InstDados/SerHist/COTAHIST_A2026.ZIP"
	client := serve(t, map[string][]byte{path: zipped(t, map[string][]byte{"COTAHIST_A2026.TXT": yearFile(-1, "20261217", "20261218")}),
		"/InstDados/SerHist/COTAHIST_A2025.ZIP": []byte("<html>")})
	days := 0
	if err := client.Year(t.Context(), 2026, func(market.Day) error { days++; return nil }); err != nil || days != 2 {
		t.Errorf("Year() = %v after %d days", err, days)
	}
	if err := client.Year(t.Context(), 2024, func(market.Day) error { return nil }); !errors.Is(err, market.ErrNotPublished) {
		t.Errorf("missing file: %v", err)
	}
	if err := client.Year(t.Context(), 2025, func(market.Day) error { return nil }); err == nil || errors.Is(err, market.ErrNotPublished) {
		t.Errorf("not a zip: %v", err)
	}
}
