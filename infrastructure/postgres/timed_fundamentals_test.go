package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
)

type slowReader struct {
	appfundamentals.Reader
}

func (slowReader) Companies(context.Context) ([]appfundamentals.CompanyData, error) {
	return []appfundamentals.CompanyData{{}}, nil
}

func (slowReader) Quotes(context.Context, int) (map[string]appfundamentals.Quote, error) {
	return nil, errors.New("connection reset")
}

func (slowReader) Closes(context.Context, []string, int) (map[string][]float64, error) {
	return map[string][]float64{}, nil
}

func TestTimedFundamentalsLogsEveryReadOfTheMarket(t *testing.T) {
	var out bytes.Buffer
	r := postgres.TimedFundamentals{Reader: slowReader{}, Log: slog.New(slog.NewJSONHandler(&out, nil))}
	if c, err := r.Companies(t.Context()); err != nil || len(c) != 1 {
		t.Fatalf("companies = %v, %v", c, err)
	}
	if _, err := r.Quotes(t.Context(), 21); err == nil {
		t.Fatal("the error was lost")
	}
	if _, err := r.Closes(t.Context(), []string{"ABCD4"}, 63); err != nil {
		t.Fatal(err)
	}
	var lines []map[string]any
	for line := range bytes.Lines(out.Bytes()) {
		var l map[string]any
		if err := json.Unmarshal(line, &l); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, l)
	}
	if len(lines) != 3 {
		t.Fatalf("lines = %v", lines)
	}
	for i, part := range []string{"companies", "quotes", "closes"} {
		if lines[i]["msg"] != "screener read" || lines[i]["part"] != part || lines[i]["duration_ms"] == nil {
			t.Errorf("line %d = %v", i, lines[i])
		}
	}
	if lines[1]["error"] != "connection reset" || lines[1]["level"] != "WARN" {
		t.Errorf("failed read = %v", lines[1])
	}
}
