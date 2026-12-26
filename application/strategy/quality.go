package strategy

import (
	"context"
	"errors"
	"time"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// Ratings rates companies on the screener's criteria. Each call reads in a
// transaction of its own.
type Ratings interface {
	Execute(ctx context.Context, input appfundamentals.ScreenInput) (appfundamentals.Screened, error)
	Company(ctx context.Context, user identity.Identity, ticker string) (appfundamentals.Detail, error)
}

// system reads the public tables for the jobs.
var system = identity.Identity{TenantID: settings.SystemTenant}

// company is what the screener knows of the company of a share: its rating,
// nil without statements, and when it made each period public.
type company struct {
	quality  *strategy.Quality
	releases []fundamentals.Release
}

// releaseAfter is the estimated day of the next results after a session,
// from what was public by it; nil when unknown.
func (c company) releaseAfter(day time.Time) *time.Time {
	if next, ok := fundamentals.NextRelease(c.releases, day); ok {
		return &next
	}
	return nil
}

// qualityOf rates the company of a ticker. The rating is today's: a
// backtest of past sessions uses it too, but the results it expects are
// those known on each session.
func qualityOf(ctx context.Context, ratings Ratings, user identity.Identity, ticker string) (company, error) {
	if ratings == nil {
		return company{}, nil
	}
	detail, err := ratings.Company(ctx, user, ticker)
	if errors.Is(err, fundamentals.ErrUnknownCompany) {
		return company{}, nil
	}
	if err != nil {
		return company{}, err
	}
	return company{&strategy.Quality{Score: detail.Evaluation.Score, Applicable: detail.Evaluation.Applicable}, detail.Releases}, nil
}

// qualities rates the companies of the liquid shares, by ticker.
func qualities(ctx context.Context, ratings Ratings) (map[string]company, error) {
	if ratings == nil {
		return nil, nil
	}
	screened, err := ratings.Execute(ctx, appfundamentals.ScreenInput{User: system})
	if err != nil {
		return nil, err
	}
	out := make(map[string]company, len(screened.Rows))
	for _, r := range screened.Rows {
		out[r.Ticker] = company{&strategy.Quality{Score: r.Evaluation.Score, Applicable: r.Evaluation.Applicable}, r.Releases}
	}
	return out, nil
}
