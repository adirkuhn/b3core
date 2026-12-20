// Package bcb reads interest rates from the Central Bank of Brazil.
package bcb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"time"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/internal/fetch"
)

// Host is the origin of the time series API.
const Host = "https://api.bcb.gov.br"

// Numbers of the series, in percent per year over 252 sessions.
const (
	selicSeries = 1178
	cdiSeries   = 4389
)

const dayFirst = "02/01/2006"

// Client downloads time series.
type Client struct {
	host string
	api  fetch.Client
}

// NewClient returns a client for the given origin.
func NewClient(host string) Client {
	return Client{host: host, api: fetch.New(30*time.Second, 10<<20)}
}

// Rates returns the rates that are published for a period of up to ten years,
// oldest first.
func (c Client) Rates(ctx context.Context, from, to time.Time) ([]market.Rate, error) {
	selic, err := c.series(ctx, selicSeries, from, to)
	if err != nil {
		return nil, fmt.Errorf("selic: %w", err)
	}
	cdi, err := c.series(ctx, cdiSeries, from, to)
	if err != nil {
		return nil, fmt.Errorf("cdi: %w", err)
	}
	byDate := make(map[time.Time]float64, len(cdi))
	for _, v := range cdi {
		byDate[v.date] = v.rate
	}
	rates := make([]market.Rate, len(selic))
	for i, v := range selic {
		rates[i] = market.Rate{Date: v.date, Selic: v.rate}
		if rate, ok := byDate[v.date]; ok {
			rates[i].CDI = &rate
		}
	}
	return rates, nil
}

type value struct {
	date time.Time
	rate float64
}

func (c Client) series(ctx context.Context, number int, from, to time.Time) ([]value, error) {
	query := url.Values{"formato": {"json"}, "dataInicial": {from.Format(dayFirst)}, "dataFinal": {to.Format(dayFirst)}}
	body, err := c.api.Get(ctx, fmt.Sprintf("%s/dados/serie/bcdata.sgs.%d/dados?%s", c.host, number, query.Encode()))
	if errors.Is(err, fetch.ErrNotFound) {
		return nil, nil // the period has no values
	}
	if err != nil {
		return nil, err
	}
	var rows []struct{ Data, Valor string }
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	values := make([]value, len(rows))
	for i, row := range rows {
		date, err := time.Parse(dayFirst, row.Data)
		if err != nil {
			return nil, err
		}
		percent, err := strconv.ParseFloat(row.Valor, 64)
		if err != nil {
			return nil, err
		}
		if !(percent >= 0 && percent < 200) {
			return nil, fmt.Errorf("implausible rate on %s", row.Data)
		}
		// Rounding removes the noise of the division.
		values[i] = value{date, math.Round(percent*1e6) / 1e8}
	}
	return values, nil
}
