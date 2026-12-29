package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"
)

const (
	// pushEvery is how often the collector sends what changed of the
	// tickers it follows all the time.
	pushEvery = 5 * time.Minute
	// focusEvery is how often it reads the focus and sends what changed of
	// the shares open in the page.
	focusEvery = 5 * time.Second
	// focusRetry is how long it waits to read the focus after a failure, such
	// as a b3core that has none yet.
	focusRetry = time.Minute
	// retryEvery is the first wait after a failed push; it doubles.
	retryEvery = 15 * time.Second
	// listEvery is how often it reads again what to follow.
	listEvery = 10 * time.Minute
	// longestWait bounds the wait after failures.
	longestWait = 2 * time.Minute
	// pollFor is how long a step waits for the news of Profit.
	pollFor = 200 * time.Millisecond
	// turnSize is how many weeklies a turn subscribes at once, and turnFor how
	// long it waits for their values before sending them.
	turnSize = 200
	turnFor  = 10 * time.Second
	// freshMore is how long past its round a weekly stays fresh in b3core.
	freshMore = 5 * time.Minute
	// DefaultWeeklyEvery is the round of the weeklies, from MinWeeklyEvery to
	// MaxWeeklyEvery.
	DefaultWeeklyEvery = 5 * time.Minute
	MinWeeklyEvery     = time.Minute
	MaxWeeklyEvery     = 15 * time.Minute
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

// Runner follows the tickers b3core lists in Profit and sends their quotes:
// the fixed ones every five minutes, the shares in focus every five seconds,
// and the weeklies in turns, once a round.
type Runner struct {
	Feed   Feed
	Client *Client
	Book   *Book
	// Chain asks b3core for the options around the money too.
	Chain bool
	Log   *slog.Logger
	// WeeklyEvery is the round of the weeklies.
	WeeklyEvery time.Duration

	fixed, weekly, focus, turn []string
	subscribed                 map[string]bool
	next                       int // the first weekly of the next turn

	listAt, focusAt, pushAt, focusPushAt, turnAt, roundAt time.Time
	blockedUntil                                          time.Time
	failures                                              int
	lastCount                                             int
	focusDown                                             bool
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

// Step reads the lists when due, moves the turn of the weeklies, takes the
// news of Profit and pushes each group when due.
func (r *Runner) Step(ctx context.Context, now time.Time) error {
	if r.listAt.IsZero() || now.Sub(r.listAt) >= listEvery {
		if err := r.list(ctx, now); err != nil {
			return err
		}
	}
	if !now.Before(r.focusAt) {
		r.readFocus(ctx, now)
	}
	var errs []error
	if r.turn != nil && now.Sub(r.turnAt) >= turnFor {
		errs = append(errs, r.push(ctx, now, r.turn, r.freshFor()))
		r.turn = nil
	}
	if r.turn == nil {
		r.startTurn(now)
	}
	if err := r.subscribe(); err != nil {
		return err
	}
	updates, err := r.Feed.Poll(pollFor)
	for _, u := range updates {
		r.Book.Apply(u.Ticker, u.Field, u.Value, now)
	}
	if err != nil {
		return err
	}
	if len(r.focus) > 0 && !now.Before(r.focusPushAt) {
		r.focusPushAt = now.Add(focusEvery)
		errs = append(errs, r.push(ctx, now, r.focus, 0))
	}
	if !now.Before(r.pushAt) {
		errs = append(errs, r.pushFixed(ctx, now))
	}
	return errors.Join(errs...)
}

func (r *Runner) list(ctx context.Context, now time.Time) error {
	lists, err := r.Client.Tickers(ctx, r.Chain)
	if err != nil {
		r.listAt = now.Add(time.Minute - listEvery) // try again in a minute
		return err
	}
	r.listAt = now
	r.fixed, r.weekly = lists.Fixed, lists.Weekly
	r.next = min(r.next, len(r.weekly))
	if n := len(r.fixed) + len(r.weekly); n != r.lastCount {
		r.Log.Info("following", "tickers", len(r.fixed), "weeklies", len(r.weekly))
		r.lastCount = n
	}
	return nil
}

// readFocus keeps the last focus when b3core fails to answer, and asks again
// a minute later: an older b3core has no focus, and that is no reason to
// stop.
func (r *Runner) readFocus(ctx context.Context, now time.Time) {
	focus, err := r.Client.Focus(ctx)
	if err != nil {
		if !r.focusDown {
			r.Log.Warn("no focus from b3core, trying again in a minute", "error", err)
			r.focusDown = true
		}
		r.focusAt = now.Add(focusRetry)
		return
	}
	r.focusDown = false
	r.focusAt = now.Add(focusEvery)
	if !slices.Equal(focus, r.focus) && len(focus) > 0 {
		r.Log.Info("focus", "tickers", len(focus))
	}
	r.focus = focus
}

// startTurn subscribes the next weeklies, as many as fit under maxTickers
// and at most turnSize, or starts a new round when this one is over and its
// time came.
func (r *Runner) startTurn(now time.Time) {
	if len(r.weekly) == 0 {
		return
	}
	if r.next >= len(r.weekly) {
		if now.Sub(r.roundAt) < r.weeklyEvery() {
			return
		}
		r.next = 0
	}
	if r.next == 0 {
		r.roundAt = now
	}
	room := min(turnSize, maxTickers-len(r.fixed)-len(r.focus))
	if room <= 0 {
		return
	}
	end := min(r.next+room, len(r.weekly))
	r.turn, r.turnAt, r.next = r.weekly[r.next:end], now, end
}

func (r *Runner) weeklyEvery() time.Duration {
	if r.WeeklyEvery <= 0 {
		return DefaultWeeklyEvery
	}
	return min(max(r.WeeklyEvery, MinWeeklyEvery), MaxWeeklyEvery)
}

// freshFor is how long a weekly of a turn stays fresh in b3core, in seconds.
func (r *Runner) freshFor() int { return int((r.weeklyEvery() + freshMore) / time.Second) }

// subscribe follows in Profit the fixed tickers, the focus and the turn, and
// nothing else.
func (r *Runner) subscribe() error {
	want := map[string]bool{}
	var all []string
	for _, group := range [][]string{r.fixed, r.focus, r.turn} {
		for _, t := range group {
			if !want[t] && len(all) < maxTickers {
				want[t] = true
				all = append(all, t)
			}
		}
	}
	if r.subscribed == nil {
		r.subscribed = map[string]bool{}
	}
	followed := make([]string, 0, len(r.subscribed))
	for t := range r.subscribed {
		followed = append(followed, t)
	}
	slices.Sort(followed)
	for _, t := range followed {
		if !want[t] {
			if err := r.Feed.Unsubscribe(t); err != nil {
				return err
			}
			delete(r.subscribed, t)
		}
	}
	for _, t := range all {
		if !r.subscribed[t] {
			if err := r.Feed.Subscribe(t); err != nil {
				return err
			}
			r.subscribed[t] = true
		}
	}
	r.Book.Keep(all)
	return nil
}

// pushFixed sends what changed of the tickers followed all the time.
func (r *Runner) pushFixed(ctx context.Context, now time.Time) error {
	inFocus := map[string]bool{}
	for _, t := range r.focus {
		inFocus[t] = true
	}
	var fixed []string
	for _, t := range r.fixed {
		if !inFocus[t] {
			fixed = append(fixed, t)
		}
	}
	if !r.Book.HasPending(now, fixed) {
		r.pushAt = now.Add(time.Second) // look again soon: the first news goes out at once
		return nil
	}
	r.pushAt = now.Add(pushEvery)
	return r.push(ctx, now, fixed, 0)
}

// push sends what changed of some tickers, unless a failure asks to wait.
func (r *Runner) push(ctx context.Context, now time.Time, tickers []string, freshFor int) error {
	if now.Before(r.blockedUntil) {
		if !now.Before(r.pushAt) {
			r.pushAt = r.blockedUntil
		}
		return nil
	}
	pending := r.Book.PendingOf(now, maxPush, tickers)
	if len(pending) == 0 {
		return nil
	}
	quotes := make([]Quote, len(pending))
	for i, p := range pending {
		quotes[i] = p.Quote
		quotes[i].FreshFor = freshFor
	}
	got, err := r.Client.Push(ctx, quotes)
	if err != nil {
		r.failures++
		wait := min(retryEvery<<min(r.failures-1, 4), longestWait)
		var busy *WaitError
		if errors.As(err, &busy) {
			wait = max(wait, busy.After)
		}
		r.blockedUntil = now.Add(wait)
		r.pushAt = r.blockedUntil
		return err
	}
	r.failures = 0
	r.Book.Ack(pending)
	r.Log.Debug("pushed", "kept", got.Kept, "ignored", got.Ignored)
	return nil
}
