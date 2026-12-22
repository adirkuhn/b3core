package market

import (
	"context"
	"errors"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/settings"
)

// Rates finds the risk-free rate of a session.
type Rates interface {
	RateOn(ctx context.Context, date time.Time) (market.Rate, error)
}

// GammaReading is the gamma of the open options of an asset in its last
// session.
type GammaReading struct {
	Ticker string
	Date   time.Time
	Spot   float64
	// Gamma is nil without open interest, volatility or rate.
	Gamma *market.Gamma
}

// ReadGamma reads the walls, the flip and the max pain of an asset. It
// belongs to no tenant, like Browse.
type ReadGamma struct {
	transactor application.Transactor
	reader     market.Reader
	rates      Rates
}

// NewReadGamma wires the use case.
func NewReadGamma(transactor application.Transactor, reader market.Reader, rates Rates) *ReadGamma {
	return &ReadGamma{transactor, reader, rates}
}

// Execute returns ErrAssetNotFound for an unknown asset.
func (uc *ReadGamma) Execute(ctx context.Context, ticker string) (GammaReading, error) {
	var r GammaReading
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		asset, err := uc.reader.Asset(ctx, ticker)
		if err != nil {
			return err
		}
		r = GammaReading{Ticker: asset.Ticker, Date: asset.Date, Spot: asset.Close}
		rate, err := uc.rates.RateOn(ctx, asset.Date)
		if errors.Is(err, market.ErrNoRate) {
			return nil
		}
		if err != nil {
			return err
		}
		options, err := uc.reader.OptionsOn(ctx, ticker, asset.Date)
		if err != nil {
			return err
		}
		if g, ok := market.GammaOf(asset.Close, asset.Date, rate.Selic, options); ok {
			r.Gamma = &g
		}
		return nil
	})
	return r, err
}
