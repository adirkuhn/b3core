package postgres

import (
	"context"
	"log/slog"
	"time"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
)

// TimedFundamentals logs how long each read of the market of the screener
// takes, and why one failed: the screener reads it in the background, where
// nobody else sees it. Only the part and the time are logged, no data.
type TimedFundamentals struct {
	appfundamentals.Reader
	Log *slog.Logger
}

// Companies implements appfundamentals.Reader.
func (r TimedFundamentals) Companies(ctx context.Context) ([]appfundamentals.CompanyData, error) {
	started := time.Now()
	out, err := r.Reader.Companies(ctx)
	r.logged(ctx, "companies", started, err)
	return out, err
}

// Quotes implements appfundamentals.Reader.
func (r TimedFundamentals) Quotes(ctx context.Context, sessions int) (map[string]appfundamentals.Quote, error) {
	started := time.Now()
	out, err := r.Reader.Quotes(ctx, sessions)
	r.logged(ctx, "quotes", started, err)
	return out, err
}

// Closes implements appfundamentals.Reader.
func (r TimedFundamentals) Closes(ctx context.Context, tickers []string, sessions int) (map[string][]float64, error) {
	started := time.Now()
	out, err := r.Reader.Closes(ctx, tickers, sessions)
	r.logged(ctx, "closes", started, err)
	return out, err
}

func (r TimedFundamentals) logged(ctx context.Context, part string, started time.Time, err error) {
	fields := []any{"part", part, "duration_ms", time.Since(started).Milliseconds()}
	if err != nil {
		r.Log.WarnContext(ctx, "screener read", append(fields, "error", err.Error())...)
		return
	}
	r.Log.InfoContext(ctx, "screener read", fields...)
}
