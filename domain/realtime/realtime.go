// Package realtime holds the 5-minute bars that the MetaTrader 5 of a user
// sends for the shares of the watchlist. They come from the broker of the
// user and stay with the user.
package realtime

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
)

// Limits of a push.
const (
	// MaxBars is how many bars one push carries.
	MaxBars = 500
	// Interval is the length of a bar.
	Interval = 5 * time.Minute
	// Window is how old a pushed bar may be.
	Window = 48 * time.Hour
	// maxPrice bounds every price.
	maxPrice = 1e6
	// MaxSessionBars is more than the bars of one session.
	MaxSessionBars = 120
)

var (
	// ErrInvalid means a push that breaks a limit, or a bar or quote that is
	// not one.
	ErrInvalid = errors.New("realtime: invalid push")
	// ErrBusy means the push could not be stored in time; the collector sends
	// it again later.
	ErrBusy = errors.New("realtime: busy")
	// ErrNoLiveQuote means the share has no fresh quote of Profit to price
	// from.
	ErrNoLiveQuote = errors.New("realtime: no fresh quote of the share")
	// ErrNoLiveIdeas means no ideas of the share were built at the prices of
	// Profit lately, to price again.
	ErrNoLiveIdeas = errors.New("realtime: no live ideas kept")
)

var shareTicker = regexp.MustCompile(`^[A-Z][A-Z0-9]{3}[0-9]{1,2}$`)

// Bar is a bar of 5 minutes of a share. At is its start.
type Bar struct {
	Ticker string
	At     time.Time
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume int64
}

func price(v float64) bool { return v > 0 && v <= maxPrice } // false for NaN

func (b Bar) valid(now time.Time) bool {
	return shareTicker.MatchString(b.Ticker) && b.At.Truncate(Interval).Equal(b.At) && b.At.Unix()%int64(Interval.Seconds()) == 0 &&
		!b.At.After(now) && !b.At.Before(now.Add(-Window)) &&
		price(b.Open) && price(b.High) && price(b.Low) && price(b.Close) && b.Volume >= 0 &&
		b.Low <= b.Open && b.Low <= b.Close && b.High >= b.Open && b.High >= b.Close
}

// Check returns ErrInvalid unless every bar is a bar of the last two days and
// the push is within MaxBars.
func Check(bars []Bar, now time.Time) error {
	if len(bars) == 0 || len(bars) > MaxBars {
		return ErrInvalid
	}
	for _, b := range bars {
		if !b.valid(now) {
			return ErrInvalid
		}
	}
	return nil
}

// Day joins the bars of a share in a session of São Paulo into one bar.
func Day(bars []Bar, ticker string, day time.Time) (chart.Bar, bool) {
	var mine []Bar
	for _, b := range bars {
		if b.Ticker == ticker && calendar.Today(b.At).Equal(day) {
			mine = append(mine, b)
		}
	}
	if len(mine) == 0 {
		return chart.Bar{}, false
	}
	slices.SortFunc(mine, func(a, b Bar) int { return a.At.Compare(b.At) })
	out := chart.Bar{Date: day, Open: mine[0].Open, High: mine[0].High, Low: mine[0].Low, Close: mine[len(mine)-1].Close}
	for _, b := range mine {
		out.High, out.Low = max(out.High, b.High), min(out.Low, b.Low)
		out.Volume += float64(b.Volume)
	}
	return out, true
}

// Repository keeps the bars in the transaction of a tenant.
type Repository interface {
	// Save adds the bars, or replaces those of the same start.
	Save(ctx context.Context, tenant, user uuid.UUID, bars []Bar, received time.Time) error
	// Since returns the bars of a share from a time, oldest first, at most
	// limit of them.
	Since(ctx context.Context, user uuid.UUID, ticker string, from time.Time, limit int) ([]Bar, error)
	// Prune removes the bars of a user older than a time.
	Prune(ctx context.Context, user uuid.UUID, before time.Time) error
}
