package realtime

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
)

const (
	// maxOpenTrades bounds the trades whose legs a collector follows.
	maxOpenTrades = 200
	// chainStrikes is how many strikes of each kind a collector follows on
	// each side of the spot.
	chainStrikes = 10
)

// Trades reads the trades of a user.
type Trades interface {
	List(ctx context.Context, user uuid.UUID, f journal.Filter) ([]journal.Trade, error)
}

// Ideas reads the ideas made after a session, one for each structure.
type Ideas interface {
	Ideas(ctx context.Context, date time.Time, underlyings []string) ([]strategy.Scenario, error)
}

// Chains reads the options of a share traded in its last session.
type Chains interface {
	Expiries(ctx context.Context, ticker string) ([]time.Time, error)
	Chain(ctx context.Context, ticker string, expiry time.Time) ([]market.OptionQuote, error)
}

// Listed tells which of some tickers are options of B3 that expire on a
// day or later.
type Listed interface {
	ListedOptions(ctx context.Context, tickers []string, on time.Time) (map[string]bool, error)
}

// Followed are the tickers whose quotes a collector sends: the shares of the
// watchlist and the options around them. Shares and Options are followed all
// the time, Weekly in turns.
type Followed struct {
	Shares, Options, Weekly []string
}

// Follow tells a collector what to subscribe.
type Follow struct{ deps Deps }

// NewFollow wires the use case.
func NewFollow(deps Deps) *Follow { return &Follow{deps} }

// Execute returns the shares of the watchlist and, in order, the options in
// the legs of the ideas whose entry the user follows and of the open trades,
// and, with chain, those around the money of each share up to
// realtime.Horizon: the monthly ones with the others, at most
// realtime.MaxFixed in all, and the weekly ones apart, at most
// realtime.MaxTickers.
func (uc *Follow) Execute(ctx context.Context, user identity.Identity, chain bool) (Followed, error) {
	var out Followed
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		items, err := uc.deps.Watchlist.List(ctx, user.UserID)
		if err != nil {
			return err
		}
		for _, i := range items {
			out.Shares = append(out.Shares, i.Ticker)
		}
		slices.Sort(out.Shares)
		out.Shares = out.Shares[:min(len(out.Shares), realtime.MaxFixed)]
		legs, err := uc.legs(ctx, user.UserID, items)
		if err != nil {
			return err
		}
		var monthly [][]string
		if chain {
			for _, share := range out.Shares {
				byExpiry, weekly, err := uc.around(ctx, share)
				if err != nil {
					return err
				}
				for i, m := range byExpiry {
					if i == len(monthly) {
						monthly = append(monthly, nil)
					}
					monthly[i] = append(monthly[i], m...)
				}
				out.Weekly = append(out.Weekly, weekly...)
			}
		}
		out.Options = realtime.Fit(legs, monthly, realtime.MaxFixed-len(out.Shares))
		slices.Sort(out.Weekly)
		out.Weekly = slices.Compact(out.Weekly)
		out.Weekly = out.Weekly[:min(len(out.Weekly), realtime.MaxTickers)]
		return nil
	})
	return out, err
}

func (uc *Follow) legs(ctx context.Context, user uuid.UUID, items []watch.Item) ([]string, error) {
	var options, underlyings []string
	followed := map[string][]strategy.Structure{}
	for _, i := range items {
		for _, e := range i.Entries {
			followed[i.Ticker] = append(followed[i.Ticker], e.Structure)
		}
		if len(i.Entries) > 0 {
			underlyings = append(underlyings, i.Ticker)
		}
	}
	if len(underlyings) > 0 {
		scenarios, err := uc.deps.Ideas.Ideas(ctx, calendar.PreviousSession(calendar.Today(uc.deps.Clock.Now())), underlyings)
		if err != nil {
			return nil, err
		}
		for _, s := range scenarios {
			if !slices.Contains(followed[s.Underlying], s.Structure) {
				continue
			}
			for _, l := range s.Legs {
				if realtime.IsOption(l.Ticker) {
					options = append(options, l.Ticker)
				}
			}
		}
	}
	open := false
	trades, err := uc.deps.Trades.List(ctx, user, journal.Filter{Closed: &open, Limit: maxOpenTrades})
	if err != nil {
		return nil, err
	}
	for _, t := range trades {
		for _, l := range t.Legs {
			if l.Exit == nil && realtime.IsOption(l.Ticker) {
				options = append(options, l.Ticker)
			}
		}
	}
	return options, nil
}

// around returns, nearest expiry first, the monthly options around the money
// of a share up to realtime.Horizon, and its weekly ones.
func (uc *Follow) around(ctx context.Context, share string) ([][]string, []string, error) {
	chains, err := chainsAhead(ctx, uc.deps.Chains, share, calendar.Today(uc.deps.Clock.Now()))
	if err != nil {
		return nil, nil, err
	}
	var monthly [][]string
	var weekly []string
	for _, chain := range chains {
		if picked := realtime.AroundTheMoney(chain, chainStrikes); len(picked) > 0 {
			monthly = append(monthly, picked)
		}
		weekly = append(weekly, realtime.WeekliesAround(chain, chainStrikes)...)
	}
	return monthly, weekly, nil
}

// chainsAhead reads the chains of a share that expire from a day up to
// realtime.Horizon after it, nearest first.
func chainsAhead(ctx context.Context, chains Chains, share string, today time.Time) ([][]market.OptionQuote, error) {
	expiries, err := chains.Expiries(ctx, share)
	if err != nil {
		return nil, err
	}
	expiries = slices.Clone(expiries)
	slices.SortFunc(expiries, time.Time.Compare)
	var out [][]market.OptionQuote
	for _, expiry := range expiries {
		if expiry.Before(today) || expiry.After(today.Add(realtime.Horizon)) {
			continue
		}
		chain, err := chains.Chain(ctx, share, expiry)
		if err != nil {
			return nil, err
		}
		out = append(out, chain)
	}
	return out, nil
}

// PushQuotesInput is a push of quotes by an API key of the realtime kind.
type PushQuotesInput struct {
	User   identity.Identity
	KeyID  uuid.UUID
	Quotes []realtime.Quote
	Origin events.Origin
}

// PushedQuotes counts what a push kept.
type PushedQuotes struct{ Kept, Ignored int }

// PushQuotes stores the quotes of the tickers a user follows. The watchlist
// reads them in the worker, after the event of the push.
type PushQuotes struct{ deps Deps }

// NewPushQuotes wires the use case.
func NewPushQuotes(deps Deps) *PushQuotes { return &PushQuotes{deps} }

// Execute returns realtime.ErrInvalid for a push that breaks a limit, and
// realtime.ErrBusy when the database could not store it in time.
func (uc *PushQuotes) Execute(ctx context.Context, in PushQuotesInput) (PushedQuotes, error) {
	now := uc.deps.Clock.Now()
	in.Quotes = realtime.CleanQuotes(in.Quotes, now)
	if err := realtime.CheckQuotes(in.Quotes, now); err != nil {
		return PushedQuotes{}, err
	}
	var retention time.Duration
	if err := uc.deps.Transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.deps.Settings.All(ctx)
		retention = settings.Values(values).RealtimeRetention()
		return err
	}); err != nil {
		return PushedQuotes{}, err
	}
	var out PushedQuotes
	err := uc.deps.Transactor.WithTenant(ctx, in.User.TenantID, func(ctx context.Context) error {
		follows, err := uc.follows(ctx, in.User.UserID)
		if err != nil {
			return err
		}
		keep, err := uc.keep(ctx, in.User.UserID, in.Quotes, follows, now)
		if err != nil {
			return err
		}
		var latest time.Time
		for _, q := range keep {
			if q.QuotedAt.After(latest) {
				latest = q.QuotedAt
			}
		}
		out.Kept, out.Ignored = len(keep), len(in.Quotes)-len(keep)
		if len(keep) > 0 {
			if err := uc.deps.Sink.Save(ctx, in.User.TenantID, in.User.UserID, keep, now); err != nil {
				return err
			}
		}
		if err := uc.deps.Quotes.Prune(ctx, in.User.UserID, now.Add(-retention)); err != nil {
			return err
		}
		payload := events.RealtimeQuotesPayload{UserID: in.User.UserID, KeyID: in.KeyID, Source: realtime.Profit, Quotes: out.Kept,
			Ignored: out.Ignored}
		if !latest.IsZero() {
			payload.Latest = latest.UTC().Format(time.RFC3339)
		}
		event, err := events.NewRealtimeQuotesReceived(in.User.TenantID, payload, in.Origin, now)
		if err != nil {
			return err
		}
		return uc.deps.Recorder.Record(ctx, event)
	})
	return out, err
}

// keep takes, in the order sent, the quotes of the tickers a user follows
// that exist, and new tickers only while the user has fewer than
// realtime.MaxStored stored, so that a key cannot fill the database.
func (uc *PushQuotes) keep(ctx context.Context, user uuid.UUID, quotes []realtime.Quote, follows func(string) bool,
	now time.Time) ([]realtime.Quote, error) {
	var options, tickers []string
	for _, q := range quotes {
		tickers = append(tickers, q.Ticker)
		if realtime.IsOption(q.Ticker) && follows(q.Ticker) {
			options = append(options, q.Ticker)
		}
	}
	listed := map[string]bool{}
	if len(options) > 0 {
		var err error
		if listed, err = uc.deps.Listed.ListedOptions(ctx, options, calendar.Today(now)); err != nil {
			return nil, err
		}
	}
	stored, err := uc.deps.Quotes.Latest(ctx, user, tickers)
	if err != nil {
		return nil, err
	}
	count, err := uc.deps.Quotes.Count(ctx, user)
	if err != nil {
		return nil, err
	}
	room := realtime.MaxStored - count
	var out []realtime.Quote
	for _, q := range quotes {
		if !follows(q.Ticker) || realtime.IsOption(q.Ticker) && !listed[q.Ticker] {
			continue
		}
		if _, known := stored[q.Ticker]; !known {
			if room <= 0 {
				continue
			}
			room--
		}
		out = append(out, q)
	}
	return out, nil
}

// follows tells the tickers a user follows, cheaply enough for each push:
// the shares of the watchlist and in focus, the options of those shares and
// the options of the open trades.
func (uc *PushQuotes) follows(ctx context.Context, user uuid.UUID) (func(string) bool, error) {
	items, err := uc.deps.Watchlist.List(ctx, user)
	if err != nil {
		return nil, err
	}
	shares, roots, legs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, i := range items {
		shares[i.Ticker], roots[i.Ticker[:4]] = true, true
	}
	focus, err := uc.deps.Focus.Active(ctx, user, uc.deps.Clock.Now())
	if err != nil {
		return nil, err
	}
	for _, f := range focus {
		shares[f.Ticker], roots[f.Ticker[:4]] = true, true
	}
	open := false
	trades, err := uc.deps.Trades.List(ctx, user, journal.Filter{Closed: &open, Limit: maxOpenTrades})
	if err != nil {
		return nil, err
	}
	for _, t := range trades {
		for _, l := range t.Legs {
			if l.Exit == nil {
				legs[l.Ticker] = true
			}
		}
	}
	return func(ticker string) bool {
		if realtime.IsOption(ticker) {
			return roots[ticker[:4]] || legs[ticker]
		}
		return shares[ticker]
	}, nil
}

// ReadQuotes reads back the quotes a user sent.
type ReadQuotes struct{ deps Deps }

// NewReadQuotes wires the use case.
func NewReadQuotes(deps Deps) *ReadQuotes { return &ReadQuotes{deps} }

// Latest returns the latest quote of each ticker found, in the order asked.
func (uc *ReadQuotes) Latest(ctx context.Context, user identity.Identity, tickers []string) ([]realtime.Quote, error) {
	var out []realtime.Quote
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		found, err := uc.deps.Quotes.Latest(ctx, user.UserID, tickers)
		for _, t := range tickers {
			if q, ok := found[t]; ok {
				out = append(out, q)
			}
		}
		return err
	})
	return out, err
}

// History returns the last quote of each minute of a ticker in the last two
// days, oldest first.
func (uc *ReadQuotes) History(ctx context.Context, user identity.Identity, ticker string) ([]realtime.Quote, error) {
	var out []realtime.Quote
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		out, err = uc.deps.Quotes.History(ctx, user.UserID, ticker, uc.deps.Clock.Now().Add(-realtime.Window), realtime.MaxHistory)
		return err
	})
	return out, err
}

// Underlying returns the fresh quotes of a share and of its options, the
// share first and the options in the order of their tickers. It returns
// realtime.ErrInvalid for a ticker that is not a share.
func (uc *ReadQuotes) Underlying(ctx context.Context, user identity.Identity, share string) ([]realtime.Quote, error) {
	if !realtime.IsTicker(share) || realtime.IsOption(share) {
		return nil, realtime.ErrInvalid
	}
	now := uc.deps.Clock.Now()
	var family []realtime.Quote
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) (err error) {
		// The options of a share share its first four letters.
		family, err = uc.deps.Quotes.Family(ctx, user.UserID, share[:4], now.Add(-realtime.MaxFresh), realtime.MaxStored)
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []realtime.Quote
	for _, q := range family {
		switch {
		case !q.Fresh(now): // stale: left out
		case q.Ticker == share:
			out = append([]realtime.Quote{q}, out...)
		case realtime.IsOption(q.Ticker):
			out = append(out, q)
		}
	}
	return out, nil
}

// MaxStatsMinutes is the most minutes of a share the stats read: two
// sessions of seven hours.
const MaxStatsMinutes = 840

// Stats measures the minutes kept of a share and its options.
type Stats struct {
	// Volatility is the realized volatility of the share, nil with too few
	// minutes.
	Volatility *float64
	// Minutes is how many minutes of the share were read.
	Minutes int
	Spreads []realtime.SpreadStat
}

// Stats returns the realized volatility of a share over the minutes kept and
// the spread of each of its options. It returns realtime.ErrInvalid for a
// ticker that is not a share.
func (uc *ReadQuotes) Stats(ctx context.Context, user identity.Identity, share string) (Stats, error) {
	if !realtime.IsTicker(share) || realtime.IsOption(share) {
		return Stats{}, realtime.ErrInvalid
	}
	from := uc.deps.Clock.Now().Add(-realtime.Window)
	var out Stats
	err := uc.deps.Transactor.WithTenant(ctx, user.TenantID, func(ctx context.Context) error {
		minutes, err := uc.deps.Quotes.History(ctx, user.UserID, share, from, MaxStatsMinutes)
		if err != nil {
			return err
		}
		out.Minutes = len(minutes)
		if v, ok := realtime.RealizedVolatility(minutes); ok {
			out.Volatility = &v
		}
		spreads, err := uc.deps.Quotes.SpreadStats(ctx, user.UserID, share[:4], from, realtime.MaxStored)
		if err != nil {
			return err
		}
		for _, s := range spreads {
			if realtime.IsOption(s.Ticker) {
				out.Spreads = append(out.Spreads, s)
			}
		}
		return nil
	})
	return out, err
}
