package strategy

import (
	"context"
	"errors"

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

// qualityOf rates the company of a ticker, nil without statements. The
// rating is today's: a backtest of past sessions uses it too.
func qualityOf(ctx context.Context, ratings Ratings, user identity.Identity, ticker string) (*strategy.Quality, error) {
	if ratings == nil {
		return nil, nil
	}
	detail, err := ratings.Company(ctx, user, ticker)
	if errors.Is(err, fundamentals.ErrUnknownCompany) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &strategy.Quality{Score: detail.Evaluation.Score, Applicable: detail.Evaluation.Applicable}, nil
}

// qualities rates the companies of the liquid shares, by ticker.
func qualities(ctx context.Context, ratings Ratings) (map[string]*strategy.Quality, error) {
	if ratings == nil {
		return nil, nil
	}
	screened, err := ratings.Execute(ctx, appfundamentals.ScreenInput{User: system})
	if err != nil {
		return nil, err
	}
	out := make(map[string]*strategy.Quality, len(screened.Rows))
	for _, r := range screened.Rows {
		out[r.Ticker] = &strategy.Quality{Score: r.Evaluation.Score, Applicable: r.Evaluation.Applicable}
	}
	return out, nil
}
