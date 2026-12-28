package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"
)

const (
	// pushEvery is how often the collector sends what changed.
	pushEvery = 15 * time.Second
	// listEvery is how often it reads again what to follow.
	listEvery = 10 * time.Minute
	// longestWait bounds the wait after failures.
	longestWait = 2 * time.Minute
	// pollFor is how long a step waits for the news of Profit.
	pollFor = 200 * time.Millisecond
)

// Update is a new value of a field of a ticker in Profit.
type Update struct {
	Ticker, Field string
	Value         any
}

// ErrClosed means Profit closed or stopped answering: the feed must open
// again.
var ErrClosed = errors.New("profit closed the RTD server")

// Feed is the RTD server of Profit.
type Feed interface {
	// Subscribe follows every field of Fields of a ticker.
	Subscribe(ticker string) error
	Unsubscribe(ticker string) error
	// Poll waits up to a time for the news of Profit and returns the values
	// that changed.
	Poll(wait time.Duration) ([]Update, error)
	Close()
}

// Runner follows the tickers b3core lists in Profit and sends their quotes.
type Runner struct {
	Feed   Feed
	Client *Client
	Book   *Book
	// Chain asks b3core for the options around the money too.
	Chain bool
	Log   *slog.Logger

	followed  []string
	listAt    time.Time
	pushAt    time.Time
	failures  int
	lastCount int
}

// Run steps until the context ends or b3core refuses the key.
func (r *Runner) Run(ctx context.Context) error {
	defer r.Feed.Close()
	for ctx.Err() == nil {
		if err := r.Step(ctx, time.Now()); errors.Is(err, ErrRefused) || errors.Is(err, ErrClosed) {
			return err
		} else if err != nil {
			r.Log.Warn("step failed", "error", err)
		}
	}
	return nil
}

// Step reads the list when due, takes the news of Profit and pushes when due.
func (r *Runner) Step(ctx context.Context, now time.Time) error {
	if r.listAt.IsZero() || now.Sub(r.listAt) >= listEvery {
		if err := r.list(ctx, now); err != nil {
			return err
		}
	}
	updates, err := r.Feed.Poll(pollFor)
	for _, u := range updates {
		r.Book.Apply(u.Ticker, u.Field, u.Value, now)
	}
	if err != nil {
		return err
	}
	if now.Before(r.pushAt) {
		return nil
	}
	return r.push(ctx, now)
}

func (r *Runner) list(ctx context.Context, now time.Time) error {
	tickers, err := r.Client.Tickers(ctx, r.Chain)
	if err != nil {
		r.listAt = now.Add(time.Minute - listEvery) // try again in a minute
		return err
	}
	r.listAt = now
	for _, t := range r.followed {
		if !slices.Contains(tickers, t) {
			if err := r.Feed.Unsubscribe(t); err != nil {
				return err
			}
		}
	}
	for _, t := range tickers {
		if !slices.Contains(r.followed, t) {
			if err := r.Feed.Subscribe(t); err != nil {
				return err
			}
		}
	}
	r.followed = tickers
	r.Book.Keep(tickers)
	if len(tickers) != r.lastCount {
		r.Log.Info("following", "tickers", len(tickers))
		r.lastCount = len(tickers)
	}
	return nil
}

func (r *Runner) push(ctx context.Context, now time.Time) error {
	pending := r.Book.Pending(now, maxPush)
	if len(pending) == 0 {
		r.pushAt = now.Add(time.Second) // look again soon: the first news goes out at once
		return nil
	}
	quotes := make([]Quote, len(pending))
	for i, p := range pending {
		quotes[i] = p.Quote
	}
	got, err := r.Client.Push(ctx, quotes)
	if err != nil {
		r.failures++
		wait := min(pushEvery<<min(r.failures-1, 4), longestWait)
		var busy *WaitError
		if errors.As(err, &busy) {
			wait = max(wait, busy.After)
		}
		r.pushAt = now.Add(wait)
		return err
	}
	r.failures = 0
	r.Book.Ack(pending)
	r.pushAt = now.Add(pushEvery)
	r.Log.Debug("pushed", "kept", got.Kept, "ignored", got.Ignored)
	return nil
}
